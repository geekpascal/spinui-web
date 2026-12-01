package agent

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"spinui/internal/summarize"
	"spinui/internal/tools"
)

// turnGit is what one agent turn does with git (see internal/tools/turns.go).
//
// In a repository SpinUI created, the turn's changes become one commit when
// the turn ends, with one message for the whole task, rather than a commit
// after every step. With SPINUI_AUTO_ROLLBACK on it still commits after each
// step, because a failed test rolls the project back to its last commit.
//
// A repository the user brought is never committed to: the changes are left
// for them to review and commit. The open project's state at the start and
// end of the turn is recorded instead ("git_checkpoint" events), and undoing
// the turn goes back to it without moving their branch.
type turnGit struct {
	git  *tools.GitService
	emit func(Event) bool
	// abs resolves a project name to its folder.
	abs func(project string) (string, error)
	// commit commits a project's pending changes, returning the hash ("" when
	// there was nothing to commit).
	commit  func(project, abs string) (string, error)
	perStep bool

	active   string          // the open project, checkpointed at the start
	changed  map[string]bool // projects the turn's file changes touched
	mutated  bool
	finished bool
}

// beginTurnGit opens the turn: the open project's uncommitted work is
// snapshotted (a hidden ref, not a commit) before the agent touches it, and
// its starting state is recorded for undo.
func (a *Agent) beginTurnGit(gitService *tools.GitService, emit func(Event) bool, taskMsg string) *turnGit {
	t := &turnGit{
		git:     gitService,
		emit:    emit,
		changed: map[string]bool{},
		perStep: autoRollbackEnabled(),
	}
	if a.tools != nil {
		t.abs = a.tools.ProjectAbsPath
		t.commit = func(project, abs string) (string, error) {
			return a.commitProjectChanges(gitService, project, abs, taskMsg)
		}
	}
	if gitService == nil || a.tools == nil {
		return t
	}
	t.start(a.tools.ActiveProjectName())
	return t
}

func (t *turnGit) start(active string) {
	if active == "" || strings.HasPrefix(active, ".") || t.abs == nil {
		return
	}
	abs, err := t.abs(active)
	if err != nil {
		return
	}
	if _, err := t.git.BeginTurn(abs); err != nil {
		t.emit(Event{Type: "notice", Content: "Could not snapshot your uncommitted work before this turn: " + err.Error()})
		return
	}
	t.active = active
	if start := t.git.TurnStart(abs); start != "" {
		t.emit(Event{Type: "git_checkpoint", Name: active, Content: "start", Output: start})
	}
}

// stepChanged notes the projects one step's file changes touched.
func (t *turnGit) stepChanged(projects map[string]bool) {
	if len(projects) == 0 {
		return
	}
	t.mutated = true
	for p := range projects {
		t.changed[p] = true
	}
	if t.perStep {
		t.commitProjects(projects)
	}
}

// finish ends the turn, once, however it ends: each changed project SpinUI
// owns gets its one commit, and the open project's end state is recorded.
func (t *turnGit) finish() {
	if t.finished || t.git == nil || t.abs == nil {
		return
	}
	t.finished = true
	if t.mutated {
		projects := map[string]bool{}
		for p := range t.changed {
			projects[p] = true
		}
		if t.active != "" {
			// Changes a command made (an install, a generator) count too.
			projects[t.active] = true
		}
		t.commitProjects(projects)
	}
	if t.active == "" {
		return
	}
	if abs, err := t.abs(t.active); err == nil {
		if end, err := t.git.FinishTurn(abs); err == nil && end != "" {
			t.emit(Event{Type: "git_checkpoint", Name: t.active, Content: "end", Output: end})
		}
	}
}

// commitProjects commits each project that is SpinUI's own. Failures never
// abort the run: the files are already on disk.
func (t *turnGit) commitProjects(projects map[string]bool) {
	names := make([]string, 0, len(projects))
	for p := range projects {
		if p != "" && !strings.HasPrefix(p, ".") {
			names = append(names, p)
		}
	}
	sort.Strings(names)
	for _, project := range names {
		abs, err := t.abs(project)
		if err != nil {
			continue
		}
		// A folder with no git at all (a project the agent just created, in a
		// turn with none open) gets its repository now and becomes SpinUI's.
		// EnsureInit leaves the user's repositories, and folders inside them,
		// as they are.
		if err := t.git.EnsureInit(abs); err != nil || !t.git.OwnsRepo(abs) {
			continue // the user's repository: theirs to review and commit
		}
		hash, err := t.commit(project, abs)
		if err == nil && hash != "" {
			t.emit(Event{Type: "git_commit", Content: fmt.Sprintf("Committed %s (%s)", project, hash), Name: project, Output: hash})
		}
	}
}

// commitProjectChanges stages a project's changes (never the user's own
// pending work, dependencies or secrets) and commits them with a message
// summarizing the task.
func (a *Agent) commitProjectChanges(gitService *tools.GitService, project, abs, taskMsg string) (string, error) {
	changeSummary, hasChanges, err := gitService.PrepareCommit(abs)
	if err != nil || !hasChanges {
		return "", err
	}

	sumCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	msg := summarize.ResolveCommitMessage(sumCtx, a.llm, project, changeSummary, taskMsg)
	return gitService.CommitStaged(abs, msg)
}
