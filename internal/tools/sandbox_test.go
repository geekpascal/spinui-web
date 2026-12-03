package tools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Each blocked case below was a working bypass of the old validator.
func TestValidateShellCommandBlocksKnownBypasses(t *testing.T) {
	ws := testWorkspace(t)
	blocked := []string{
		"rm -rf .",
		"rm -rf *",
		"rm -fr /",
		"rm -r -f ..",
		`rm -rf "."`,
		"rm -rf ~",
		"echo hi\nwhoami",
		"echo hi & whoami",
		"echo hi\r\nwhoami",
		"cat /etc/passwd",
		"cp /etc/passwd stolen.txt",
		"ls ~",
		"tar -czf out.tgz ~/.ssh",
		"cat $HOME/.ssh/id_rsa",
		`node -e "require('fs').rmSync('/', {recursive: true})"`,
		`python3 -c "import os; os.system('id')"`,
		"ls | xargs sh -c 'id'",
		"find . -name x -exec bash -c id ;",
		"git -c core.fsmonitor=id status",
		`git config core.fsmonitor "id"`,
		`git config alias.x "!id"`,
		"git config --global user.name x",
		"echo x > .git/config",
		"cp payload go-project/.git/hooks/pre-commit",
		"powershell -Command Get-ChildItem",
	}
	for _, cmd := range blocked {
		if _, err := validateShellCommand(ws, cmd, "go-project"); err == nil {
			t.Errorf("expected blocked: %q", cmd)
		}
	}
}

func TestValidateShellCommandAllowsEverydayCommands(t *testing.T) {
	ws := testWorkspace(t)
	allowed := []string{
		"rm -rf node_modules",
		"rm -rf ./dist",
		"go test ./...",
		"go build ./... 2>&1",
		"npm run build > build.log 2>&1",
		"npm run dev &",
		`grep -rn "/api/users" .`,
		`sed -i 's|/old|/new|g' main.go`,
		"awk '{print $1}' main.go",
		"git status",
		"git log --oneline -5",
		"git config user.name SpinUI",
		"ls -la",
		"cat main.go | head -20",
		"curl -sS https://example.com -o page.html",
		"echo done && go vet ./...",
		"node server.js",
		"python3 manage.py migrate",
		"cat ../go-project/main.go",
	}
	for _, cmd := range allowed {
		if _, err := validateShellCommand(ws, cmd, "go-project"); err != nil {
			t.Errorf("expected allowed: %q, got %v", cmd, err)
		}
	}
}

func TestSplitCommandChainKeepsRedirections(t *testing.T) {
	got := splitCommandChain("go build ./... 2>&1 && echo ok &> log.txt; echo 'a;b' & echo \"c&&d\"")
	want := []string{"go build ./... 2>&1 ", " echo ok &> log.txt", " echo 'a;b' ", " echo \"c&&d\""}
	if len(got) != len(want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("part %d: got %q, want %q", i, got[i], want[i])
		}
	}
}

func TestResolveRefusesSymlinkEscape(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need extra privileges on Windows")
	}
	ws := testWorkspace(t)
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("s3cret"), 0o600); err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(ws.rootAbs, "go-project")
	if err := os.Symlink(outside, filepath.Join(project, "escape")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(project, "main.go"), filepath.Join(project, "alias.go")); err != nil {
		t.Fatal(err)
	}

	for _, rel := range []string{"go-project/escape/secret.txt", "go-project/escape/new-file.txt", "go-project/escape"} {
		if _, err := ws.Resolve(rel); err == nil {
			t.Errorf("Resolve(%q) followed a symlink out of the workspace", rel)
		}
	}
	if _, err := ws.Resolve("go-project/alias.go"); err != nil {
		t.Errorf("a link that stays inside the project should resolve: %v", err)
	}
}

func newSandboxRegistry(t *testing.T) (*Registry, string) {
	t.Helper()
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	reg, err := NewRegistry("sandbox-test")
	if err != nil {
		t.Fatal(err)
	}
	root := reg.workspace.rootAbs
	if err := os.MkdirAll(filepath.Join(root, "app", "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "app", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "app", "src", "x.js"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return reg, root
}

func runTool(t *testing.T, reg *Registry, name string, args map[string]any) Result {
	t.Helper()
	raw, _ := json.Marshal(args)
	return reg.Run(name, string(raw))
}

func TestDeleteToolsRefuseRootsAndOpenedFolders(t *testing.T) {
	reg, root := newSandboxRegistry(t)

	userFolder := t.TempDir()
	if err := os.WriteFile(filepath.Join(userFolder, "precious.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := reg.workspace.MountProject("my-code", userFolder); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{".", "my-code"} {
		if res := runTool(t, reg, "delete_dir", map[string]any{"path": path}); res.Error == "" {
			t.Errorf("delete_dir(%q) succeeded", path)
		}
	}
	if _, err := os.Stat(filepath.Join(userFolder, "precious.txt")); err != nil {
		t.Fatal("the opened folder was deleted")
	}

	reg.SetActiveProject("app")
	if res := runTool(t, reg, "delete_dir", map[string]any{"path": "app"}); res.Error == "" {
		t.Error("delete_dir on the open project itself succeeded")
	}
	if res := runTool(t, reg, "delete_dir", map[string]any{"path": "my-code"}); res.Error == "" {
		t.Error("delete_dir reached outside the open project")
	}
	if res := runTool(t, reg, "delete_file", map[string]any{"path": "app/src/x.js"}); res.Error != "" {
		t.Errorf("deleting a file inside the open project should work: %s", res.Error)
	}
	if res := runTool(t, reg, "delete_dir", map[string]any{"path": "app/src"}); res.Error != "" {
		t.Errorf("deleting a folder inside the open project should work: %s", res.Error)
	}
	if _, err := os.Stat(filepath.Join(root, "app")); err != nil {
		t.Fatal("the open project itself disappeared")
	}
}

func TestFileToolsRefuseGitInternals(t *testing.T) {
	reg, root := newSandboxRegistry(t)
	reg.SetActiveProject("app")

	res := runTool(t, reg, "write_file", map[string]any{"path": "app/.git/config", "content": "[core]\n\tfsmonitor = id\n"})
	if res.Error == "" || !strings.Contains(res.Error, ".git") {
		t.Fatalf("write_file into .git: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(root, "app", ".git", "config")); err == nil {
		t.Fatal(".git/config was written")
	}
	if res := runTool(t, reg, "append_file", map[string]any{"path": "app/.git/hooks/pre-commit", "content": "id"}); res.Error == "" {
		t.Fatal("append_file into .git succeeded")
	}
	if res := runTool(t, reg, "delete_dir", map[string]any{"path": "app/.git"}); res.Error == "" {
		t.Fatal("delete_dir of .git succeeded")
	}
}

func TestSanitizedEnvDropsSecrets(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-secret")
	t.Setenv("GITHUB_TOKEN", "ghp_secret")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "aws-secret")
	t.Setenv("SPINUI_SANDBOX_PLAIN", "visible")
	env := strings.Join(SanitizedEnv(), "\n")
	for _, leaked := range []string{"sk-ant-secret", "ghp_secret", "aws-secret"} {
		if strings.Contains(env, leaked) {
			t.Errorf("secret %q leaked into the child environment", leaked)
		}
	}
	if !strings.Contains(env, "SPINUI_SANDBOX_PLAIN=visible") {
		t.Error("ordinary variables must still pass through")
	}
	if !strings.Contains(env, "PATH=") {
		t.Error("PATH must still pass through")
	}
}

func TestCheckOpenableFolderRefusesHomeAndRoot(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}
	for _, p := range []string{home, filepath.Dir(home), string(filepath.Separator)} {
		if err := CheckOpenableFolder(p); err == nil {
			t.Errorf("CheckOpenableFolder(%q) allowed it", p)
		}
	}
	if err := CheckOpenableFolder(t.TempDir()); err != nil {
		t.Errorf("a normal project folder was refused: %v", err)
	}
}

func TestMountsIgnoreSavedHomeFolder(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}
	root := t.TempDir()
	data := `{"projects":{"everything":` + strconvQuote(home) + `,"ok":` + strconvQuote(t.TempDir()) + `}}`
	if err := os.WriteFile(mountsPath(root), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	w := &Workspace{Root: root, rootAbs: root}
	if err := w.ReloadMounts(); err != nil {
		t.Fatal(err)
	}
	if w.IsMounted("everything") {
		t.Fatal("a saved home-folder mount was loaded")
	}
	if !w.IsMounted("ok") {
		t.Fatal("a normal saved mount was dropped")
	}
}

func strconvQuote(s string) string {
	raw, _ := json.Marshal(s)
	return string(raw)
}

func TestUseSkillTool(t *testing.T) {
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	reg, root := newSandboxRegistry(t)
	reg.SetActiveProject("app")

	offered := func() bool {
		for _, d := range reg.Definitions() {
			if d["function"].(map[string]any)["name"] == "use_skill" {
				return true
			}
		}
		return false
	}
	if offered() {
		t.Fatal("use_skill offered with no skills installed")
	}
	if digest, _ := reg.SkillsDigest(); digest != "" {
		t.Fatal("skills digest without skills")
	}

	dir := filepath.Join(root, "app", ".spinui", "skills", "changelog")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	md := "---\nname: changelog\ndescription: Keep CHANGELOG.md in Keep a Changelog format.\n---\nAdd entries under Unreleased."
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}

	if !offered() {
		t.Fatal("use_skill not offered once a skill exists")
	}
	digest, names := reg.SkillsDigest()
	if !strings.Contains(digest, "`changelog` [project]: Keep CHANGELOG.md") || len(names) != 1 {
		t.Fatalf("digest = %q", digest)
	}
	res := runTool(t, reg, "use_skill", map[string]any{"name": "changelog"})
	if res.Error != "" || !strings.Contains(res.Output, "Add entries under Unreleased.") {
		t.Fatalf("use_skill = %+v", res)
	}
	if res := runTool(t, reg, "use_skill", map[string]any{"name": "nope"}); !strings.Contains(res.Error, "available: changelog") {
		t.Fatalf("unknown skill = %+v", res)
	}
}
