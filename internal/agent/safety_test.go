package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"spinui/internal/tools"
)

func newSessionRegistry(t *testing.T, session string) *tools.Registry {
	t.Helper()
	reg, err := tools.NewRegistry(session)
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// Two sessions with a file at the same relative path must never see each
// other's content through the read cache.
func TestToolCacheIsPerSession(t *testing.T) {
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	a := newSessionRegistry(t, "session-a")
	b := newSessionRegistry(t, "session-b")
	for reg, body := range map[*tools.Registry]string{a: "from A", b: "from B"} {
		dir := filepath.Join(reg.WorkspaceRoot(), "app")
		if !filepath.IsAbs(dir) {
			t.Skip("WorkspaceRoot is not absolute in this build")
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	args := readFileArgs("app/index.html")
	resA, _ := runToolCached(a, "read_file", args)
	resB, cached := runToolCached(b, "read_file", args)
	if cached {
		t.Fatal("session B was served from session A's cache")
	}
	if !strings.Contains(resA.Output, "from A") || !strings.Contains(resB.Output, "from B") {
		t.Fatalf("wrong content: A=%q B=%q", resA.Output, resB.Output)
	}
}

func TestToolCacheDropsResultsComputedBeforeAWrite(t *testing.T) {
	c := newToolCache()
	gen := c.generation()
	c.clear() // a write lands while the read was in flight
	c.setAt(gen, "read_file", `{"path":"x"}`, "stale")
	if _, ok := c.get("read_file", `{"path":"x"}`); ok {
		t.Fatal("a result computed before the write was cached")
	}
	c.setAt(c.generation(), "read_file", `{"path":"x"}`, "fresh")
	if v, ok := c.get("read_file", `{"path":"x"}`); !ok || v != "fresh" {
		t.Fatalf("fresh result not cached: %v %v", v, ok)
	}
}

func TestReadFileArgsEscapesPaths(t *testing.T) {
	got := readFileArgs(`C:\proj\"odd".js`)
	if got != `{"path":"C:\\proj\\\"odd\".js"}` {
		t.Fatalf("readFileArgs = %s", got)
	}
}

func TestAutoRollbackIsOptIn(t *testing.T) {
	t.Setenv("SPINUI_AUTO_ROLLBACK", "")
	if autoRollbackEnabled() {
		t.Fatal("auto-rollback must be off unless SPINUI_AUTO_ROLLBACK=1")
	}
	t.Setenv("SPINUI_AUTO_ROLLBACK", "1")
	if !autoRollbackEnabled() {
		t.Fatal("SPINUI_AUTO_ROLLBACK=1 should enable it")
	}
}

func TestSuiteCouldNotRun(t *testing.T) {
	cases := []struct {
		command string
		res     tools.Result
		want    bool
	}{
		{"pytest", tools.Result{ExitCode: 127, Output: "sh: pytest: command not found"}, true},
		{"pytest", tools.Result{ExitCode: 5, Output: "no tests ran"}, true},
		{"npm test", tools.Result{ExitCode: 1, Output: "Error: no test specified"}, true},
		{"go test ./...", tools.Result{ExitCode: -1, Error: "auto-test timed out after 2m0s"}, true},
		{"go test ./...", tools.Result{ExitCode: 1, Output: "--- FAIL: TestX"}, false},
		{"pytest", tools.Result{ExitCode: 1, Output: "1 failed, 3 passed"}, false},
	}
	for _, tc := range cases {
		if got := suiteCouldNotRun(tc.command, tc.res); got != tc.want {
			t.Errorf("suiteCouldNotRun(%q, %+v) = %v, want %v", tc.command, tc.res, got, tc.want)
		}
	}
}
