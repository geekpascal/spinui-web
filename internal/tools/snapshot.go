package tools

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Snapshots protect the user's uncommitted work without committing it.
//
// Before each agent turn SpinUI records the project's working tree — changed
// and untracked files, honouring .gitignore — as a commit object under a hidden
// ref. It is built with a throwaway index, so the user's branch, index and
// files are never touched and `git log` / `git status` look exactly as before.
//
// Undoing a turn resets to the commit before the agent's first change and then
// lays that turn's snapshot back on top, so the user's edits return exactly as
// they were, still uncommitted. Before any reset, the current state is also
// saved (refs/spinui/safety/…), so nothing is ever unrecoverable.
const (
	baselineRefPrefix = "refs/spinui/baseline/"
	safetyRefPrefix   = "refs/spinui/safety/"
	snapshotIdentity  = "SpinUI"
	snapshotEmail     = "spinui@localhost"
)

// refStamp names a saved state: the time, then a random part. Two agents can
// save states in one repository at the same moment (two worktrees share their
// refs), and a name taken twice would quietly replace the first state.
func refStamp() string {
	stamp := time.Now().UTC().Format("20060102-150405.000000000")
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return stamp
	}
	return stamp + "-" + hex.EncodeToString(b)
}

// BeginTurn snapshots a project before an agent turn and remembers it, so the
// turn's commits can leave the user's pending changes out (see PrepareCommit)
// and undo can bring them back. Returns the snapshot hash, or "" when the
// working tree matches HEAD and there is nothing to protect.
func (g *GitService) BeginTurn(projectPath string) (string, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return "", nil
	}
	if err := g.EnsureInit(projectPath); err != nil {
		return "", err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	snap, err := g.snapshotLocked(projectPath, baselineRefPrefix, "before agent turn")
	if err != nil {
		return "", err
	}
	if g.turnBase == nil {
		g.turnBase = make(map[string]string)
	}
	g.turnBase[filepath.Clean(projectPath)] = snap
	return snap, nil
}

// snapshotLocked writes the working tree as a commit under prefix and returns
// its hash, or "" when it equals HEAD. Caller holds g.mu.
func (g *GitService) snapshotLocked(projectPath, prefix, label string) (string, error) {
	head := gitQuiet(projectPath, "rev-parse", "--verify", "-q", "HEAD")

	index := filepath.Join(os.TempDir(), fmt.Sprintf("spinui-index-%d-%d", os.Getpid(), time.Now().UnixNano()))
	defer os.Remove(index)
	env := []string{"GIT_INDEX_FILE=" + index}

	if head != "" {
		if _, err := gitExec(projectPath, env, "read-tree", head); err != nil {
			return "", err
		}
	}
	// Secrets are kept in a snapshot (a local ref, never pushed), so undo can
	// bring back a .env the agent changed; dependencies are not.
	if err := addAllExcept(projectPath, env, neverStaged); err != nil {
		return "", err
	}
	tree, err := gitExec(projectPath, env, "write-tree")
	if err != nil {
		return "", err
	}
	if head != "" && tree == gitQuiet(projectPath, "rev-parse", head+"^{tree}") {
		return "", nil
	}

	args := []string{"commit-tree", tree, "-m", "SpinUI snapshot: " + label}
	if head != "" {
		args = append(args, "-p", head)
	}
	identity := []string{
		"GIT_AUTHOR_NAME=" + snapshotIdentity, "GIT_AUTHOR_EMAIL=" + snapshotEmail,
		"GIT_COMMITTER_NAME=" + snapshotIdentity, "GIT_COMMITTER_EMAIL=" + snapshotEmail,
	}
	snap, err := gitExec(projectPath, identity, args...)
	if err != nil {
		return "", err
	}
	ref := prefix + refStamp()
	if _, err := gitExec(projectPath, nil, "update-ref", ref, snap); err != nil {
		return "", err
	}
	return snap, nil
}

// pendingUntouched lists the paths the user had changed when the turn began
// (snapshot vs the HEAD it was taken on) that still look exactly as they did
// then — i.e. the agent has not touched them. Paths are relative to
// projectPath, which may be a folder inside the repository. Caller holds g.mu.
func (g *GitService) pendingUntouched(projectPath string) []string {
	snap := g.turnBase[filepath.Clean(projectPath)]
	if snap == "" {
		return nil
	}
	base := gitQuiet(projectPath, "rev-parse", "--verify", "-q", snap+"^")
	var changed string
	if base != "" {
		changed, _ = gitExec(projectPath, nil, "diff", "--no-renames", "--relative", "--name-only", "-z", base, snap)
	} else {
		changed, _ = gitExec(projectPath, nil, "ls-tree", "-r", "--name-only", "-z", snap)
	}
	var untouched []string
	for _, path := range strings.Split(changed, "\x00") {
		if path == "" {
			continue
		}
		then := gitQuiet(projectPath, "rev-parse", "--verify", "-q", snap+":./"+path)
		now := ""
		if info, err := os.Lstat(filepath.Join(projectPath, filepath.FromSlash(path))); err == nil && !info.IsDir() {
			now, _ = gitExec(projectPath, nil, "hash-object", "--", path)
		}
		if then == now {
			untouched = append(untouched, path)
		}
	}
	return untouched
}

// unstageLocked removes paths from the index again, leaving the files as they
// are. Caller holds g.mu.
func unstageLocked(projectPath string, paths []string) {
	if len(paths) == 0 {
		return
	}
	if gitQuiet(projectPath, "rev-parse", "--verify", "-q", "HEAD") == "" {
		gitExec(projectPath, nil, append([]string{"rm", "-r", "-q", "--cached", "--ignore-unmatch", "--"}, paths...)...)
		return
	}
	gitExec(projectPath, nil, append([]string{"reset", "-q", "--"}, paths...)...)
}

// baselineFor finds the newest turn snapshot taken on base (its parent; ""
// for an unborn branch) no later than the commit being undone.
func baselineFor(projectPath, base, undoneCommit string) string {
	refs, err := gitExec(projectPath, nil, "for-each-ref", "--sort=-refname", "--format=%(objectname)", baselineRefPrefix)
	if err != nil || refs == "" {
		return ""
	}
	limit, _ := strconv.ParseInt(gitQuiet(projectPath, "log", "-1", "--format=%ct", undoneCommit), 10, 64)
	for _, snap := range strings.Fields(refs) {
		parent := gitQuiet(projectPath, "rev-parse", "--verify", "-q", snap+"^")
		if parent != base {
			continue
		}
		at, _ := strconv.ParseInt(gitQuiet(projectPath, "log", "-1", "--format=%ct", snap), 10, 64)
		if limit == 0 || at <= limit {
			return snap
		}
	}
	return ""
}

// restoreLocked lays a snapshot's files over the working tree and puts the
// index back on HEAD, so its changes are uncommitted again exactly as they
// were — modified, deleted and untracked files alike. Caller holds g.mu.
func restoreLocked(projectPath, snap string) error {
	if _, err := gitExec(projectPath, nil, "read-tree", "-u", "--reset", snap+"^{tree}"); err != nil {
		return err
	}
	if gitQuiet(projectPath, "rev-parse", "--verify", "-q", "HEAD") == "" {
		_, err := gitExec(projectPath, nil, "read-tree", "--empty")
		return err
	}
	_, err := gitExec(projectPath, nil, "reset", "-q")
	return err
}

// gitExec runs git in dir with extra environment and returns trimmed stdout.
func gitExec(dir string, env []string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %v — %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(stdout.String()), nil
}

// emptyNestedRepoRE matches git refusing a folder that is a git repository
// of its own with no commit yet:
//
//	error: 'Untitled/' does not have a commit checked out
var emptyNestedRepoRE = regexp.MustCompile(`'([^']+)' does not have a commit checked out`)

// addAll is `git add -A`, leaving out nested git repositories that have no
// commit yet. Git can't stage such a folder, and while one is there it
// refuses to stage anything at all, so a stray empty repository (an
// "Untitled" folder someone ran git init in) would stop every snapshot and
// commit. A nested repository with commits is staged as git always stages
// one: a pointer to its commit, not its files.
//
// It stages for a commit, so dependencies and secrets (neverStaged and
// neverCommitted) are left out too, whatever the project's .gitignore says.
func addAll(dir string, env []string) error {
	return addAllExcept(dir, env, append(append([]string{}, neverStaged...), neverCommitted...))
}

// addAllExcept is addAll leaving out patterns, through an excludes file given
// to this one command: the user's own git is unaffected.
//
// It stages dir and what is under it, nothing else: for a project that is a
// folder inside a larger repository, the rest of that repository is not the
// project's to stage.
func addAllExcept(dir string, env []string, patterns []string) error {
	var args []string
	if excludes, cleanup := stagingExcludes(dir, patterns); excludes != "" {
		defer cleanup()
		args = append(args, "-c", "core.excludesFile="+excludes)
	}
	args = append(args, "add", "-A", "--", ".")
	excluded := map[string]bool{}
	for {
		_, err := gitExec(dir, env, args...)
		if err == nil {
			return nil
		}
		progress := false
		for _, m := range emptyNestedRepoRE.FindAllStringSubmatch(err.Error(), -1) {
			if excluded[m[1]] {
				continue
			}
			excluded[m[1]] = true
			progress = true
			// git names the folder from the top of the repository.
			args = append(args, ":(top,exclude,literal)"+m[1])
		}
		if !progress {
			return err
		}
	}
}

// gitQuiet runs git in dir and returns trimmed stdout, or "" on failure.
func gitQuiet(dir string, args ...string) string {
	out, _ := gitExec(dir, nil, args...)
	return out
}
