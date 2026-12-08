package tools

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ── Connect preflight ───────────────────────────────────────────
//
// Pointing a project at a repository that already has commits is the one GitHub
// operation that can end badly, and it used to be done blind: SpinUI wired up
// origin, pushed, and whatever git said about the result was the first anyone
// heard of it. By then origin was already set, so a rejected push left the
// project half-connected while the dialog — still working from the status it
// read when it opened — drew the "create a repository" form again with a
// rejection banner on top. Nothing in that state told the user what had
// happened or what to do next.
//
// PlanConnect answers the question first, while everything local is still
// untouched: what is in that repository, and how does it relate to what is
// here? Every branch of the publish flow is then a deliberate choice rather
// than a guess that git gets to veto.

// ConnectVerdict is what should happen when a project is pointed at a repo.
type ConnectVerdict string

const (
	// ConnectPush — nothing on the remote is in the way. Either the repository
	// is empty, or the branch is new to it, or its tip is already an ancestor of
	// HEAD. A plain push is correct and cannot lose anything.
	ConnectPush ConnectVerdict = "push"

	// ConnectUpToDate — the branch is on GitHub at exactly this commit.
	ConnectUpToDate ConnectVerdict = "up-to-date"

	// ConnectFastForward — GitHub is ahead on a shared history and this project
	// has nothing of its own to add. Pulling is the whole operation.
	ConnectFastForward ConnectVerdict = "fast-forward"

	// ConnectDiverged — a shared history that both sides have built on. The
	// project genuinely belongs to this repository, so origin is worth wiring
	// up, but resolving the split is a merge and SpinUI does not merge.
	ConnectDiverged ConnectVerdict = "diverged"

	// ConnectUnrelated — two different projects that happen to share a name.
	// Pushing would either be rejected or graft a stranger's tree into somebody's
	// repository as a second, disconnected history.
	ConnectUnrelated ConnectVerdict = "unrelated"

	// ConnectAdopt — the folder is empty and the repository is not. The user
	// asked to connect the two; the only reading of that which does not throw
	// away the repository is to bring it down.
	ConnectAdopt ConnectVerdict = "adopt"
)

// ConnectPlan is the preflight verdict plus everything the dialog needs to
// explain it. Message is written for the user, not for a log.
type ConnectPlan struct {
	Verdict      ConnectVerdict `json:"verdict"`
	Branch       string         `json:"branch"`
	RemoteBranch string         `json:"remoteBranch,omitempty"`
	RemoteEmpty  bool           `json:"remoteEmpty"`
	Ahead        int            `json:"ahead"`
	Behind       int            `json:"behind"`
	Message      string         `json:"message"`
}

// Blocked reports whether the plan says to stop rather than push.
func (p ConnectPlan) Blocked() bool {
	return p.Verdict == ConnectDiverged || p.Verdict == ConnectUnrelated
}

// ConnectRequest describes the connection being considered.
type ConnectRequest struct {
	ProjectPath string
	RemoteURL   string
	// Branch is the local branch that would be pushed.
	Branch string
	// DefaultBranch is the repository's default, as GitHub reports it. It is
	// what a history comparison falls back to when Branch is new to the remote.
	DefaultBranch string
	// LocalEmpty says the project folder held no files of the user's own when
	// the operation started — measured before SpinUI initialized anything, since
	// `git init` leaves behind a commit and a .gitignore of its own.
	LocalEmpty bool
}

// connectScratchNS holds refs fetched purely to answer the preflight question.
// They live outside refs/remotes so nothing about origin is implied by a check
// that may yet conclude the two repositories should not be connected at all.
const connectScratchNS = "refs/spinui/connect/"

// LsRemoteTimeout bounds the branch listing, which talks to GitHub but
// downloads no objects.
const LsRemoteTimeout = 30 * time.Second

// PreflightFetchTimeout bounds the object fetch the history comparison needs.
const PreflightFetchTimeout = 3 * time.Minute

// remoteHeads lists a remote's branches and their tip commits without
// downloading a single object. An empty map means an empty repository.
func remoteHeads(remoteURL string) (map[string]string, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return nil, fmt.Errorf("git is not installed")
	}

	ctx, cancel := context.WithTimeout(context.Background(), LsRemoteTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", "ls-remote", "--heads", "--", authenticatedURL(remoteURL))
	cmd.Env = gitEnv()
	out, err := cmd.CombinedOutput()
	clean := redactRemote(strings.TrimSpace(string(out)))
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("GitHub did not answer in time — check your network connection")
		}
		lower := strings.ToLower(clean)
		switch {
		case strings.Contains(lower, "not found"), strings.Contains(lower, "repository not found"):
			return nil, fmt.Errorf("that repository could not be reached — check the token can see it")
		case strings.Contains(lower, "authentication failed"),
			strings.Contains(lower, "could not read username"),
			strings.Contains(lower, "terminal prompts disabled"):
			return nil, fmt.Errorf("GitHub rejected the token — check it has the 'repo' scope and has not expired")
		case clean == "":
			return nil, fmt.Errorf("could not read the repository's branches")
		}
		return nil, fmt.Errorf("could not read the repository's branches: %s", clean)
	}

	heads := make(map[string]string)
	for _, line := range strings.Split(clean, "\n") {
		sha, ref, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if !ok {
			continue
		}
		if name := strings.TrimPrefix(ref, "refs/heads/"); name != ref && name != "" {
			heads[name] = sha
		}
	}
	return heads, nil
}

// PlanConnect decides what connecting this project to this repository should
// do, without changing anything about either.
func (g *GitService) PlanConnect(req ConnectRequest) (ConnectPlan, error) {
	branch := req.Branch
	if branch == "" {
		branch = g.CurrentBranch(req.ProjectPath)
	}
	plan := ConnectPlan{Branch: branch}

	heads, err := remoteHeads(req.RemoteURL)
	if err != nil {
		return plan, err
	}

	if len(heads) == 0 {
		plan.RemoteEmpty = true
		if req.LocalEmpty {
			plan.Verdict = ConnectUnrelated
			plan.Message = "Both this project and the repository are empty — there is nothing to connect yet. " +
				"Add a file first."
			return plan, nil
		}
		plan.Verdict = ConnectPush
		plan.Message = "The repository is empty — this project becomes its first commit."
		return plan, nil
	}

	// An empty folder against a repository with history: the user pointed one at
	// the other, and the only non-destructive reading is to bring the repository
	// down rather than push an empty tree over it.
	if req.LocalEmpty {
		plan.Verdict = ConnectAdopt
		plan.RemoteBranch = pickRemoteBranch(heads, branch, req.DefaultBranch)
		plan.Message = fmt.Sprintf(
			"This project has no files of its own yet, so SpinUI will bring %s down from GitHub "+
				"instead of pushing an empty project over it.", plan.RemoteBranch)
		return plan, nil
	}

	remoteSHA, onRemote := heads[branch]
	if !onRemote {
		// The branch is new to this repository. That is an ordinary feature
		// branch when the two share a history — and a footgun when they do not,
		// because the push would succeed and leave the repository holding two
		// unconnected trees.
		compare := pickRemoteBranch(heads, req.DefaultBranch, "")
		related, err := g.sharesHistoryWith(req.ProjectPath, req.RemoteURL, compare, heads[compare])
		if err != nil {
			return plan, err
		}
		if !related {
			plan.Verdict = ConnectUnrelated
			plan.RemoteBranch = compare
			plan.Message = fmt.Sprintf(
				"That repository already holds a different project — its %s branch shares no history with this one. "+
					"Pushing would leave two unrelated projects in the same repository.", compare)
			return plan, nil
		}
		plan.Verdict = ConnectPush
		plan.RemoteBranch = branch
		plan.Message = fmt.Sprintf("%s does not exist on GitHub yet — the push creates it.", branch)
		return plan, nil
	}
	plan.RemoteBranch = branch

	head, err := gitOut(req.ProjectPath, "rev-parse", "HEAD")
	if err != nil {
		return plan, fmt.Errorf("this project has no commits yet")
	}

	scratch := connectScratchNS + branch
	if err := g.fetchScratch(req.ProjectPath, req.RemoteURL, branch, scratch); err != nil {
		return plan, err
	}
	defer g.deleteRef(req.ProjectPath, scratch)

	switch {
	case head == remoteSHA:
		plan.Verdict = ConnectUpToDate
		plan.Message = fmt.Sprintf("%s on GitHub is already at this exact commit.", branch)

	case isAncestor(req.ProjectPath, scratch, "HEAD"):
		plan.Verdict = ConnectPush
		plan.Ahead = countRevs(req.ProjectPath, scratch+"..HEAD")
		plan.Message = fmt.Sprintf("This project continues %s — %d commit%s to push.",
			branch, plan.Ahead, plural(plan.Ahead))

	case isAncestor(req.ProjectPath, "HEAD", scratch):
		plan.Verdict = ConnectFastForward
		plan.Behind = countRevs(req.ProjectPath, "HEAD.."+scratch)
		plan.Message = fmt.Sprintf("GitHub is %d commit%s ahead on %s — SpinUI will pull them in.",
			plan.Behind, plural(plan.Behind), branch)

	case hasMergeBase(req.ProjectPath, "HEAD", scratch):
		plan.Verdict = ConnectDiverged
		plan.Behind, plan.Ahead = countBothWays(req.ProjectPath, scratch, "HEAD")
		plan.Message = fmt.Sprintf(
			"%s has split from GitHub: %d commit%s here that GitHub does not have, and %d there that this "+
				"project does not. A plain push would be rejected, so the split has to be resolved first.",
			branch, plan.Ahead, plural(plan.Ahead), plan.Behind)

	default:
		plan.Verdict = ConnectUnrelated
		plan.Message = fmt.Sprintf(
			"That repository already has its own %s branch, built from a completely different history. "+
				"This is a different project that happens to share the name.", branch)
	}
	return plan, nil
}

// sharesHistoryWith reports whether HEAD and a remote branch have any commit in
// common. A remote with no usable branch to compare against is treated as
// unrelated: the honest answer to "does this belong here?" is then "no idea",
// and stopping is the safe reading of that.
func (g *GitService) sharesHistoryWith(projectPath, remoteURL, branch, sha string) (bool, error) {
	if branch == "" || sha == "" {
		return false, nil
	}
	scratch := connectScratchNS + branch
	if err := g.fetchScratch(projectPath, remoteURL, branch, scratch); err != nil {
		return false, err
	}
	defer g.deleteRef(projectPath, scratch)
	return hasMergeBase(projectPath, "HEAD", scratch), nil
}

// fetchScratch downloads one remote branch into a ref of SpinUI's own, so the
// histories can be compared locally.
func (g *GitService) fetchScratch(projectPath, remoteURL, branch, ref string) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), PreflightFetchTimeout)
	defer cancel()

	refspec := fmt.Sprintf("+refs/heads/%s:%s", branch, ref)
	cmd := exec.CommandContext(ctx, "git", "fetch", "--no-tags", "--",
		authenticatedURL(remoteURL), refspec)
	cmd.Dir = projectPath
	cmd.Env = gitEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("reading %s from GitHub timed out — check your network connection", branch)
		}
		return fmt.Errorf("could not read %s from GitHub: %s",
			branch, redactRemote(strings.TrimSpace(string(out))))
	}
	return nil
}

func (g *GitService) deleteRef(projectPath, ref string) {
	cmd := exec.Command("git", "update-ref", "-d", ref)
	cmd.Dir = projectPath
	_ = cmd.Run()
}

// AdoptRemoteBranch makes an empty project into a working copy of a branch that
// already exists on origin, upstream and all. It is only ever reached for a
// folder that held nothing of the user's own.
func (g *GitService) AdoptRemoteBranch(projectPath, branch string) error {
	if branch == "" {
		return fmt.Errorf("no branch to check out")
	}
	if err := g.FetchBranch(projectPath, branch); err != nil {
		return err
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	tracking := "refs/remotes/origin/" + branch
	if _, err := gitOut(projectPath, "rev-parse", "--verify", tracking); err != nil {
		return fmt.Errorf("GitHub has no %s branch to check out", branch)
	}

	cmd := exec.Command("git", "checkout", "-B", branch, "--track", tracking)
	cmd.Dir = projectPath
	cmd.Env = gitEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("could not check out %s: %s",
			branch, redactRemote(strings.TrimSpace(string(out))))
	}
	return nil
}

// FetchBranch updates one branch's remote-tracking ref from origin. Fetch does
// the same for whichever branch happens to be checked out; adopting a branch
// needs to name one that is not.
func (g *GitService) FetchBranch(projectPath, branch string) error {
	remote := g.RemoteURL(projectPath)
	if remote == "" {
		return fmt.Errorf("this project has no GitHub remote yet")
	}
	if branch == "" {
		return fmt.Errorf("no branch to fetch")
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), PreflightFetchTimeout)
	defer cancel()

	refspec := fmt.Sprintf("+refs/heads/%s:refs/remotes/origin/%s", branch, branch)
	cmd := exec.CommandContext(ctx, "git", "fetch", "--no-tags", "--", authenticatedURL(remote), refspec)
	cmd.Dir = projectPath
	cmd.Env = gitEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("fetch timed out — check your network connection")
		}
		return fmt.Errorf("fetch failed: %s", redactRemote(strings.TrimSpace(string(out))))
	}
	return nil
}

// UnsetRemote removes origin. Used to undo a connection that turned out to be
// wrong, so a refused publish does not leave the project pointing somewhere the
// user was told it must not push.
func (g *GitService) UnsetRemote(projectPath string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	cmd := exec.Command("git", "remote", "remove", "origin")
	cmd.Dir = projectPath
	_ = cmd.Run()
}

// ProjectHasFiles reports whether a project folder holds anything of the user's
// own. Git's bookkeeping, SpinUI's scratch space, and the .gitignore SpinUI
// writes when it initializes a repository do not count — the question being
// asked is "did this person put anything here", and all three are answers
// SpinUI gave itself.
//
// It must be called before EnsureInit, which is what creates the last two.
func ProjectHasFiles(projectPath string) bool {
	entries, err := os.ReadDir(projectPath)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		switch entry.Name() {
		case ".git", ".spinui":
			continue
		case ".gitignore":
			if isSpinUIGitignore(filepath.Join(projectPath, entry.Name())) {
				continue
			}
		}
		return true
	}
	return false
}

// gitignoreDefaults are the ignore rules every SpinUI-initialized project gets.
//
// The credential entries are the important ones. Commits stage with
// `git add -A` and "Publish to GitHub" pushes whatever was committed, so a
// project whose .gitignore misses .env will publish a live API key the first
// time the agent writes one. The negations keep .env.example — the file the
// agent is told to write instead — visible.
var gitignoreDefaults = []string{
	".spinui",
	"node_modules",
	".DS_Store",
	".env",
	".env.*",
	"!.env.example",
	"!.env.sample",
	"*.pem",
	"__pycache__/",
	"*.pyc",
	".venv/",
	"venv/",
	"*.log",
}

// spinUIGitignore is what ensureGitignore writes into a repository SpinUI
// initialized itself.
var spinUIGitignore = "# SpinUI defaults\n" + strings.Join(gitignoreDefaults, "\n") + "\n"

// legacySpinUIGitignore is what SpinUI wrote before the credential entries were
// added. Projects created then are still recognised as untouched scaffolding.
const legacySpinUIGitignore = ".spinui\nnode_modules\n.DS_Store\n"

// earlierSpinUIGitignore is what SpinUI wrote before the virtualenv and log
// entries were added (v0.4.10 and earlier), recognised the same way.
const earlierSpinUIGitignore = "# SpinUI defaults\n.spinui\nnode_modules\n.DS_Store\n.env\n.env.*\n" +
	"!.env.example\n!.env.sample\n*.pem\n__pycache__/\n*.pyc\n"

// isSpinUIGitignore reports whether a .gitignore is one SpinUI wrote and the
// user never edited — which is what lets ProjectHasFiles treat a project
// containing only scaffolding as empty.
func isSpinUIGitignore(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	got := strings.TrimSpace(string(data))
	return got == strings.TrimSpace(spinUIGitignore) ||
		got == strings.TrimSpace(earlierSpinUIGitignore) ||
		got == strings.TrimSpace(legacySpinUIGitignore)
}

// pickRemoteBranch chooses which remote branch to work with: the preferred one
// when the remote has it, then the fallback, then whatever is there.
func pickRemoteBranch(heads map[string]string, preferred, fallback string) string {
	for _, name := range []string{preferred, fallback, "main", "master"} {
		if name == "" {
			continue
		}
		if _, ok := heads[name]; ok {
			return name
		}
	}
	// Deterministic rather than map-random, so the message a user reads twice
	// says the same thing twice.
	best := ""
	for name := range heads {
		if best == "" || name < best {
			best = name
		}
	}
	return best
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func isAncestor(projectPath, maybeAncestor, descendant string) bool {
	cmd := exec.Command("git", "merge-base", "--is-ancestor", maybeAncestor, descendant)
	cmd.Dir = projectPath
	return cmd.Run() == nil
}

func hasMergeBase(projectPath, a, b string) bool {
	_, err := gitOut(projectPath, "merge-base", a, b)
	return err == nil
}

func countRevs(projectPath, revRange string) int {
	out, err := gitOut(projectPath, "rev-list", "--count", revRange)
	if err != nil {
		return 0
	}
	var n int
	fmt.Sscanf(out, "%d", &n)
	return n
}

// countBothWays returns how far apart two refs are, left first.
func countBothWays(projectPath, left, right string) (int, int) {
	out, err := gitOut(projectPath, "rev-list", "--left-right", "--count", left+"..."+right)
	if err != nil {
		return 0, 0
	}
	var l, r int
	fmt.Sscanf(out, "%d %d", &l, &r)
	return l, r
}
