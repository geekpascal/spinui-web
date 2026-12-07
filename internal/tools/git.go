package tools

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// GitService manages auto-commit for workspace projects.
type GitService struct {
	mu      sync.Mutex
	inited  map[string]bool
	rootDir string
	// turnBase is the snapshot BeginTurn took for each project path: the
	// user's pending work at the start of the current agent turn.
	turnBase map[string]string
}

// NewGitService creates a git service for a workspace.
func NewGitService(rootDir string) *GitService {
	return &GitService{
		inited:  make(map[string]bool),
		rootDir: rootDir,
	}
}

// ensureGitignore writes SpinUI's defaults into a project's .gitignore.
//
// Only ever called on a repository SpinUI itself initialized. A repository that
// already existed — cloned, or a folder the user opened — belongs to the user:
// its .gitignore gains only .spinui/, once that folder exists
// (ignoreSpinUIFolder), and dependencies and secrets are kept out of anything
// SpinUI stages by its own excludes (neverStaged), not by rewriting their file.
func ensureGitignore(projectPath string) {
	gitignorePath := filepath.Join(projectPath, ".gitignore")
	data, err := os.ReadFile(gitignorePath)
	if err != nil {
		_ = os.WriteFile(gitignorePath, []byte(spinUIGitignore), 0644)
		return
	}

	// Top up every missing default, not just .spinui. Commits stage with
	// `git add -A`, so a pattern that is missing here is a file that gets
	// committed — and for .env that means a live credential pushed to GitHub
	// by the publish flow. Projects created before a default was added get
	// it retroactively on their next commit.
	content := string(data)
	var missing []string
	for _, pattern := range gitignoreDefaults {
		if !gitignoreHasPattern(content, pattern) {
			missing = append(missing, pattern)
		}
	}
	if len(missing) == 0 {
		return
	}

	if len(content) > 0 && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	content += "\n# Added by SpinUI\n" + strings.Join(missing, "\n") + "\n"
	_ = os.WriteFile(gitignorePath, []byte(content), 0644)
}

// gitignoreHasPattern reports whether an ignore rule is already present,
// matching whole lines so that "*.pem" is not considered covered by a comment
// mentioning it, and ".env" is not satisfied by ".env.example".
func gitignoreHasPattern(content, pattern string) bool {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if line == pattern {
			return true
		}
	}
	return false
}

// EnsureInit initializes a git repo inside the project if not already done.
//
// Only a folder with no git at all gets one, which makes it SpinUI's (see
// turns.go). A repository the user brought, a worktree or submodule (whose
// .git is a file pointing at another repository), and a folder inside the
// working tree of one of the user's repositories are left as they are.
func (g *GitService) EnsureInit(projectPath string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.ensureRepoLocked(projectPath)
}

// PrepareCommit stages all changes and returns a text summary for commit messages.
func (g *GitService) PrepareCommit(projectPath string) (summary string, hasChanges bool, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if _, err := exec.LookPath("git"); err != nil {
		return "", false, nil
	}

	if err := g.ensureRepoLocked(projectPath); err != nil {
		return "", false, err
	}
	// A folder inside the user's repository has no repository of its own to
	// commit in, and committing (then publishing) the whole of theirs from it
	// is not what anyone asked for.
	if !isRepoRoot(projectPath) {
		return "", false, errInsideRepo(projectPath)
	}

	if err := addAll(projectPath, nil); err != nil {
		return "", false, fmt.Errorf("git add failed: %w", err)
	}
	// The user's own pending changes that the agent has not touched stay
	// theirs: uncommitted, and out of an AI-written commit.
	unstageLocked(projectPath, g.pendingUntouched(projectPath))

	cmd := exec.Command("git", "diff", "--cached", "--quiet")
	cmd.Dir = projectPath
	if err := cmd.Run(); err == nil {
		return "", false, nil
	}

	summary = g.stagedSummaryLocked(projectPath)
	return summary, true, nil
}

// CommitStaged creates a commit from already-staged changes.
func (g *GitService) CommitStaged(projectPath, message string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.commitStagedLocked(projectPath, message)
}

// Commit stages all changes and commits with the given message.
func (g *GitService) Commit(projectPath, message string) (string, error) {
	summary, hasChanges, err := g.PrepareCommit(projectPath)
	if err != nil || !hasChanges {
		return "", err
	}
	_ = summary
	return g.CommitStaged(projectPath, message)
}

func (g *GitService) ensureRepoLocked(projectPath string) error {
	gitDir := filepath.Join(projectPath, ".git")
	info, err := os.Lstat(gitDir)
	switch {
	case err == nil:
		if !g.inited[projectPath] {
			// The user's repository: SpinUI never commits to it (see
			// turns.go). .spinui stays out of git locally until the folder
			// exists and goes into the project's .gitignore
			// (ignoreSpinUIFolder). A .git file has no info/exclude here.
			if info.IsDir() {
				excludeSpinUILocally(projectPath)
			}
			g.inited[projectPath] = true
		}
		return nil
	case !os.IsNotExist(err):
		return err
	case !g.mayInit(projectPath):
		// A folder inside the user's repository is part of theirs.
		g.inited[projectPath] = true
		return nil
	}

	cmd := exec.Command("git", "init")
	cmd.Dir = projectPath
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git init failed: %v — %s", err, string(out))
	}
	markOwned(projectPath)
	ensureGitignore(projectPath)
	excludeSpinUILocally(projectPath)
	anchorRepoRoot(projectPath)
	_ = addAll(projectPath, nil)
	g.inited[projectPath] = true
	return nil
}

// anchorRepoRoot gives a freshly initialized repo its root commit: empty but
// for the .gitignore SpinUI wrote, when it wrote the whole file.
//
// Without it the agent's first commit becomes the root, and "restore the state
// before this commit" has no parent to resolve — reverting the first turn of a
// project would fail. The .gitignore goes in with it because otherwise it
// would never be committed: each turn leaves work that was already pending,
// and the agent never touched, out of its commit. A .gitignore the folder
// already had stays the user's, uncommitted. Best-effort: a machine with no
// git identity configured still gets a working repo, just without the anchor.
func anchorRepoRoot(projectPath string) {
	if isSpinUIGitignore(filepath.Join(projectPath, ".gitignore")) {
		gitQuiet(projectPath, "add", "--", ".gitignore")
	}
	cmd := exec.Command("git", "commit", "--allow-empty", "-m", anchorSubject)
	cmd.Dir = projectPath
	cmd.CombinedOutput()
}

func (g *GitService) stagedSummaryLocked(projectPath string) string {
	var b strings.Builder

	statCmd := exec.Command("git", "diff", "--cached", "--name-status")
	statCmd.Dir = projectPath
	if out, err := statCmd.Output(); err == nil {
		if s := strings.TrimSpace(string(out)); s != "" {
			b.WriteString("Files:\n")
			b.WriteString(s)
		}
	}

	statCmd = exec.Command("git", "diff", "--cached", "--stat")
	statCmd.Dir = projectPath
	if out, err := statCmd.Output(); err == nil {
		if s := strings.TrimSpace(string(out)); s != "" {
			if b.Len() > 0 {
				b.WriteString("\n\n")
			}
			b.WriteString("Stats:\n")
			b.WriteString(s)
		}
	}

	patchCmd := exec.Command("git", "diff", "--cached", "-U1")
	patchCmd.Dir = projectPath
	if out, err := patchCmd.Output(); err == nil {
		if s := strings.TrimSpace(string(out)); s != "" {
			if b.Len() > 0 {
				b.WriteString("\n\n")
			}
			b.WriteString("Patch:\n")
			const maxPatch = 8000
			if len(s) > maxPatch {
				s = s[:maxPatch] + "\n... (diff truncated)"
			}
			b.WriteString(s)
		}
	}

	return b.String()
}

func (g *GitService) commitStagedLocked(projectPath, message string) (string, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return "", nil
	}

	if message == "" {
		message = fmt.Sprintf("#HS: changes at %s", time.Now().Format(time.RFC3339))
	}

	cmd := exec.Command("git", "diff", "--cached", "--quiet")
	cmd.Dir = projectPath
	if err := cmd.Run(); err == nil {
		return "", nil
	}

	cmd = exec.Command("git", "commit", "-m", message)
	cmd.Dir = projectPath
	out, err := cmd.CombinedOutput()
	if err != nil {
		if strings.Contains(string(out), "nothing to commit") ||
			strings.Contains(string(out), "working tree clean") {
			return "", nil
		}
		return "", fmt.Errorf("git commit failed: %v — %s", err, string(out))
	}

	cmd = exec.Command("git", "rev-parse", "--short", "HEAD")
	cmd.Dir = projectPath
	hashOut, err := cmd.Output()
	if err != nil {
		return "committed", nil
	}

	return strings.TrimSpace(string(hashOut)), nil
}

// Log returns recent commit history for a project.
func (g *GitService) Log(projectPath string, maxCommits int) ([]GitCommit, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return nil, nil
	}

	if maxCommits <= 0 {
		maxCommits = 20
	}

	// Just let git log run. If it fails, it might not be a git repo, or has no commits yet.
	cmd := exec.Command("git", "log", fmt.Sprintf("--max-count=%d", maxCommits),
		"--format=%H|%h|%s|%ai", "--no-merges")
	cmd.Dir = projectPath
	out, err := cmd.Output()
	if err != nil {
		return nil, nil // Not a git repo or no commits
	}

	var commits []GitCommit
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "|", 4)
		if len(parts) == 4 {
			commits = append(commits, GitCommit{
				FullHash:  parts[0],
				ShortHash: parts[1],
				Message:   parts[2],
				Date:      parts[3],
			})
		}
	}
	return commits, nil
}

// RestoreFile restores a file to its state at a given commit. filePath is
// relative to projectPath, which may be a folder inside a larger repository:
// "<commit>:./path" makes git resolve it from there, not the repository root.
func (g *GitService) RestoreFile(projectPath, commitHash, filePath string) (string, error) {
	rel := strings.TrimLeft(filepath.ToSlash(filePath), "/")
	rel = strings.TrimPrefix(rel, "./")
	cmd := exec.Command("git", "show", fmt.Sprintf("%s:./%s", commitHash, rel))
	cmd.Dir = projectPath
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("cannot restore %s from %s: %v", filePath, commitHash, err)
	}
	return string(out), nil
}

// StatusMap returns a mapping of relative file paths to their git status (M, U, D, A)
func (g *GitService) StatusMap(projectPath string) (map[string]string, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return nil, fmt.Errorf("git is not installed")
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	// -z gives NUL-separated records with paths left verbatim; the default
	// output quotes and escapes anything non-ASCII ("caf\303\251.go"), which
	// then matches no row in the explorer. -uall lists files inside untracked
	// directories one by one instead of collapsing them to "dir/".
	//
	// If it's not a repo, return empty cleanly.
	//
	// Porcelain paths are relative to the repository root. For a project that
	// is a folder inside a larger repository, "-- ." keeps the rest of the
	// repository out and the folder's prefix is stripped from every key.
	cmd := exec.Command("git", "status", "--porcelain", "-z", "-uall", "--", ".")
	cmd.Dir = projectPath
	out, err := cmd.Output()
	if err != nil {
		// likely not a git repo
		return map[string]string{}, nil
	}
	prefix := ""
	if !isRepoRoot(projectPath) {
		prefix = gitQuiet(projectPath, "rev-parse", "--show-prefix")
	}

	status := make(map[string]string)
	records := strings.Split(string(out), "\x00")
	for i := 0; i < len(records); i++ {
		record := records[i]
		if len(record) < 4 {
			continue
		}
		index, worktree := record[0], record[1]
		filePath := record[3:]

		// Rename and copy records are followed by a second record holding the
		// original path. Consume it so it is not parsed as its own entry - that
		// is what produced the unusable "old -> new" key.
		if index == 'R' || index == 'C' || worktree == 'R' || worktree == 'C' {
			i++
		}

		// Git status codes, mapped onto the U / M / D vocabulary the explorer
		// draws. A renamed or copied file is new at this path, so it reads as U.
		var mappedState string
		switch {
		case index == '?' || worktree == '?':
			mappedState = "U"
		case index == 'A' || index == 'R' || index == 'C':
			mappedState = "U"
		case index == 'D' || worktree == 'D':
			mappedState = "D"
		default:
			mappedState = "M" // edits, type changes, and unmerged paths
		}

		if prefix != "" {
			if !strings.HasPrefix(filePath, prefix) {
				continue
			}
			filePath = strings.TrimPrefix(filePath, prefix)
		}
		status[filePath] = mappedState
	}
	return status, nil
}

// Checkpoint creates a tagged checkpoint the user can revert to.
func (g *GitService) Checkpoint(projectPath, label string) error {
	cmd := exec.Command("git", "tag", "-f", sanitizeGitTag(label))
	cmd.Dir = projectPath
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("checkpoint failed: %v — %s", err, string(out))
	}
	return nil
}

// Rollback moves HEAD to ref and resets the working tree to match that commit,
// after saving the current state the way Restore does.
func (g *GitService) Rollback(projectPath, ref string) (string, error) {
	head, _, err := g.Restore(projectPath, ref)
	return head, err
}

// Restore is File history's "restore this version": it moves HEAD to ref and
// resets the working tree to match. First it saves the current state, which is
// the branch tip plus any uncommitted work, under refs/spinui/safety/. That is
// never a commit on the user's branch, so `git log` gains nothing, yet the
// restore can be undone: the snapshot's parent is the old branch tip, and
// `git checkout <snapshot> -- <file>` brings a file back.
//
// It returns the new HEAD and the snapshot's hash.
func (g *GitService) Restore(projectPath, ref string) (head, saved string, err error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", "", fmt.Errorf("commit ref is required")
	}
	if _, err := exec.LookPath("git"); err != nil {
		return "", "", fmt.Errorf("git is not installed")
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	if err := g.ensureRepoLocked(projectPath); err != nil {
		return "", "", err
	}
	if !isRepoRoot(projectPath) {
		return "", "", errInsideRepo(projectPath)
	}
	target := gitQuiet(projectPath, "rev-parse", "--verify", "-q", ref+"^{commit}")
	if target == "" {
		return "", "", fmt.Errorf("unknown commit %q", ref)
	}

	saved, err = g.saveStateLocked(projectPath, "before restore")
	if err != nil {
		return "", "", fmt.Errorf("could not save the current state before restoring: %w", err)
	}
	delete(g.turnBase, filepath.Clean(projectPath))

	if _, err := gitExec(projectPath, nil, "reset", "--hard", target); err != nil {
		return "", saved, fmt.Errorf("restore failed: %w", err)
	}
	if _, err := gitExec(projectPath, nil, "clean", "-fd"); err != nil {
		return "", saved, fmt.Errorf("cleanup failed: %w", err)
	}
	head = gitQuiet(projectPath, "rev-parse", "HEAD")
	if head == "" {
		head = target
	}
	return head, saved, nil
}

// errInsideRepo refuses a whole-repository operation from a project that is
// only a folder of a larger repository: reset --hard and clean there would
// throw away the user's work everywhere else in it, and a commit (then a
// publish) would take the whole of their repository along.
func errInsideRepo(projectPath string) error {
	top := enclosingRepo(projectPath)
	if top == "" {
		return fmt.Errorf("%s is not a git repository", projectPath)
	}
	return fmt.Errorf("%s is a folder inside the git repository at %s; SpinUI won't reset or commit that whole repository from it", projectPath, top)
}

// saveStateLocked records what a reset is about to throw away under
// refs/spinui/safety/: a snapshot of the working tree when it differs from
// HEAD, or else HEAD itself, so commits the reset drops stay reachable.
// Returns "" only for a repository with no commits and nothing to save.
// Caller holds g.mu.
func (g *GitService) saveStateLocked(projectPath, label string) (string, error) {
	snap, err := g.snapshotLocked(projectPath, safetyRefPrefix, label)
	if err != nil || snap != "" {
		return snap, err
	}
	head := gitQuiet(projectPath, "rev-parse", "--verify", "-q", "HEAD")
	if head == "" {
		return "", nil
	}
	ref := safetyRefPrefix + refStamp()
	if _, err := gitExec(projectPath, nil, "update-ref", ref, head); err != nil {
		return "", err
	}
	return head, nil
}

// RollbackBefore restores a project to the state it had immediately before
// commitHash was made — the commit and everything after it go, and the user's
// uncommitted work from that moment comes back from the turn's snapshot (see
// snapshot.go). Whatever is on disk right now is saved first under
// refs/spinui/safety/, so an undo can itself be recovered.
//
// Normally "before" is the commit's parent. A root commit has none — repos
// created before SpinUI anchored them with an empty initial commit, or folders
// opened while still unborn — so the branch returns to its unborn state.
// Ignored files (node_modules, .env) survive either path.
func (g *GitService) RollbackBefore(projectPath, commitHash string) (string, error) {
	commitHash = strings.TrimSpace(commitHash)
	if commitHash == "" {
		return "", fmt.Errorf("commit ref is required")
	}
	if _, err := exec.LookPath("git"); err != nil {
		return "", fmt.Errorf("git is not installed")
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	if err := g.ensureRepoLocked(projectPath); err != nil {
		return "", err
	}
	if !isRepoRoot(projectPath) {
		return "", errInsideRepo(projectPath)
	}
	full := gitQuiet(projectPath, "rev-parse", "--verify", "-q", commitHash+"^{commit}")
	if full == "" {
		return "", fmt.Errorf("unknown commit %q", commitHash)
	}
	if _, err := g.snapshotLocked(projectPath, safetyRefPrefix, "before undo"); err != nil {
		return "", fmt.Errorf("could not save the current state before undoing: %w", err)
	}
	delete(g.turnBase, filepath.Clean(projectPath))

	parent := gitQuiet(projectPath, "rev-parse", "--verify", "-q", full+"^")
	if parent != "" {
		if _, err := gitExec(projectPath, nil, "reset", "--hard", parent); err != nil {
			return "", fmt.Errorf("rollback failed: %w", err)
		}
	} else {
		// Root commit: unwind to an empty repository.
		if _, err := gitExec(projectPath, nil, "update-ref", "-d", "HEAD"); err != nil {
			return "", fmt.Errorf("rollback failed: %w", err)
		}
		gitExec(projectPath, nil, "read-tree", "--empty")
	}
	if _, err := gitExec(projectPath, nil, "clean", "-fd"); err != nil {
		return "", fmt.Errorf("cleanup failed: %w", err)
	}

	if snap := baselineFor(projectPath, parent, full); snap != "" {
		if err := restoreLocked(projectPath, snap); err != nil {
			return parent, fmt.Errorf("files rolled back, but your earlier uncommitted changes could not be restored (they are saved as %s): %w", snap, err)
		}
	}
	return parent, nil
}

// RewindCommits takes a repository SpinUI created back to before the agent's
// commits, once undo has put their files back (UndoTurns): the branch moves
// to the first commit's parent and the index follows, while the files on
// disk stay as they are. It moves only over those commits. When the branch
// has anything else on top (the user's own commit), or the first commit is
// the root, the branch stays and the undo shows as uncommitted changes. The
// commits stay reachable from the safety ref UndoTurns saved. moved says
// whether the branch moved.
func (g *GitService) RewindCommits(projectPath string, commits []string) (moved bool, err error) {
	if len(commits) == 0 {
		return false, nil
	}
	if _, err := exec.LookPath("git"); err != nil {
		return false, fmt.Errorf("git is not installed")
	}
	g.mu.Lock()
	defer g.mu.Unlock()

	ours := map[string]bool{}
	for _, c := range commits {
		if full := verifyCommit(projectPath, c); full != "" {
			ours[full] = true
		}
	}
	first := verifyCommit(projectPath, commits[0])
	if first == "" {
		return false, nil
	}
	parent := gitQuiet(projectPath, "rev-parse", "--verify", "-q", first+"^")
	if parent == "" {
		return false, nil
	}
	list, err := gitExec(projectPath, nil, "rev-list", parent+"..HEAD")
	if err != nil {
		return false, err
	}
	onTop := strings.Fields(list)
	if len(onTop) == 0 {
		return false, nil
	}
	for _, c := range onTop {
		if !ours[c] {
			return false, nil
		}
	}
	if _, err := gitExec(projectPath, nil, "reset", "-q", "--mixed", parent); err != nil {
		return false, err
	}
	return true, nil
}

// DiffSinceCommit shows what changed since a given commit.
func (g *GitService) DiffSinceCommit(projectPath, ref string) (string, error) {
	cmd := exec.Command("git", "diff", ref, "--stat")
	cmd.Dir = projectPath
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// GitCommit represents one commit in the history.
type GitCommit struct {
	FullHash  string `json:"fullHash"`
	ShortHash string `json:"shortHash"`
	Message   string `json:"message"`
	Date      string `json:"date"`
	// OnRemote is set when the project has a GitHub remote: true if the commit
	// is reachable from the upstream, false if it is still local-only.
	OnRemote *bool `json:"onRemote,omitempty"`
}

func sanitizeGitTag(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-.")
	if out == "" {
		return "checkpoint"
	}
	return out
}

// GitTool returns the git_history tool for the agent.
func (g *GitService) GitTool(workspace *Workspace) Tool {
	return Tool{
		Name:        "git_history",
		Description: "View recent git commit history for a project. Shows what changed and when, including commit hashes for potential rollbacks.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"project": map[string]any{
					"type":        "string",
					"description": "Project folder name, e.g. my-app",
				},
			},
			"required": []string{"project"},
		},
		Execute: func(args map[string]any) Result {
			project, _ := args["project"].(string)
			if project == "" {
				return Result{Error: "project is required"}
			}

			abs, err := workspace.Resolve(project)
			if err != nil {
				return Result{Error: err.Error()}
			}

			commits, err := g.Log(abs, 30)
			if err != nil {
				return Result{Error: err.Error()}
			}
			if len(commits) == 0 {
				return Result{Output: "No git history for " + project + ". In a project SpinUI created, each task is committed when it ends; in the user's own repository nothing is committed unless they ask."}
			}

			var out strings.Builder
			out.WriteString(fmt.Sprintf("Git history for %s:\n\n", project))
			for i, c := range commits {
				out.WriteString(fmt.Sprintf("%d. %s — %s (%s)\n", i+1, c.ShortHash, c.Message, c.Date))
			}
			return Result{Output: out.String()}
		},
	}
}
