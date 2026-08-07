package agent

import (
	"context"
	"fmt"
	"strings"
	"time"

	"spinui/internal/summarize"
	"spinui/internal/tools"
)

func (a *Agent) commitMutatedProjects(ctx context.Context, gitService *tools.GitService, projects map[string]bool, emit func(Event) bool, taskMsg string) {
	if len(projects) == 0 || gitService == nil {
		return
	}
	for project := range projects {
		if project == "" || strings.HasPrefix(project, ".") {
			continue
		}
		hash, commitErr := a.commitProjectChanges(ctx, gitService, project, taskMsg)
		if commitErr == nil && hash != "" {
			emit(Event{Type: "git_commit", Content: fmt.Sprintf("Committed %s (%s)", project, hash), Name: project, Output: hash})
		}
	}
}

// autoCommitStep commits any project that has pending changes. Failures are
// logged but never abort the run — the generated files are already on disk.
func (a *Agent) autoCommitStep(ctx context.Context, gitService *tools.GitService, emit func(Event) bool, taskMsg string) {
	if gitService == nil || a.tools == nil {
		return
	}
	active := a.tools.ActiveProjectName()
	if active == "" || strings.HasPrefix(active, ".") {
		return
	}
	hash, err := a.commitProjectChanges(ctx, gitService, active, taskMsg)
	if err == nil && hash != "" {
		emit(Event{Type: "git_commit", Content: fmt.Sprintf("Final commit %s (%s)", active, hash), Name: active, Output: hash})
	}
}

func (a *Agent) commitProjectChanges(ctx context.Context, gitService *tools.GitService, project, taskMsg string) (string, error) {
	abs, err := a.tools.ProjectAbsPath(project)
	if err != nil {
		return "", err
	}

	changeSummary, hasChanges, err := gitService.PrepareCommit(abs)
	if err != nil || !hasChanges {
		return "", err
	}

	sumCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	msg := summarize.ResolveCommitMessage(sumCtx, a.llm, project, changeSummary, taskMsg)
	return gitService.CommitStaged(abs, msg)
}
