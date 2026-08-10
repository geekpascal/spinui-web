package tools

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestEnsurePowerShellUTF8InjectsPreamble(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		command string
		want    bool
	}{
		{"command flag", `powershell -Command "Get-Content app.js"`, true},
		{"short flag", `powershell -c "Get-Content app.js"`, true},
		{"no profile", `powershell.exe -NoProfile -Command "Get-Content app.js"`, true},
		{"pwsh", `pwsh -Command "Get-Content app.js"`, true},
		{"positional", `powershell "Get-Content app.js"`, true},
		{"after pipe", `echo hi | powershell -Command "Get-Content app.js"`, true},
		{"file script is left alone", `powershell -File "build.ps1"`, false},
		{"encoded command is left alone", `powershell -EncodedCommand "ZQBjAGgAbwA="`, false},
		{"single quoted text is left alone", `powershell -Command 'Get-Content app.js'`, false},
		{"unrelated command", `git status`, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ensurePowerShellUTF8(tc.command)
			injected := strings.Contains(got, psUTF8Preamble)
			if injected != tc.want {
				t.Fatalf("injected = %v, want %v (result: %s)", injected, tc.want, got)
			}
			if tc.want && !strings.Contains(got, `"`+psUTF8Preamble) {
				t.Errorf("preamble was not placed inside the quoted command: %s", got)
			}
		})
	}
}

func TestEnsurePowerShellUTF8IsIdempotent(t *testing.T) {
	t.Parallel()

	once := ensurePowerShellUTF8(`powershell -Command "Get-Content app.js"`)
	twice := ensurePowerShellUTF8(once)
	if once != twice {
		t.Fatalf("second pass changed the command:\n once: %s\ntwice: %s", once, twice)
	}
}

func TestShellBaseEnvForcesPythonUTF8OnWindows(t *testing.T) {
	t.Parallel()

	env := shellBaseEnv()
	hasUTF8, hasIO := false, false
	for _, e := range env {
		if e == "PYTHONUTF8=1" {
			hasUTF8 = true
		}
		if e == "PYTHONIOENCODING=utf-8" {
			hasIO = true
		}
	}
	if runtime.GOOS == "windows" {
		if !hasUTF8 || !hasIO {
			t.Fatalf("Windows shell env missing Python UTF-8 vars: utf8=%v io=%v", hasUTF8, hasIO)
		}
	} else if hasUTF8 || hasIO {
		t.Fatalf("non-Windows shell env unexpectedly set Python UTF-8 vars")
	}

	color := colorEnv()
	if runtime.GOOS == "windows" {
		joined := strings.Join(color, "\n")
		if !strings.Contains(joined, "PYTHONUTF8=1") {
			t.Fatal("colorEnv should include Windows Python UTF-8 vars")
		}
	}
}

// The real regression: a UTF-8 source file read back through PowerShell has to
// survive intact rather than arriving as mojibake.
func TestRunShellCommandReadsUTF8FileThroughPowerShell(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("PowerShell encoding behaviour is Windows-specific")
	}

	ws := testWorkspace(t)
	r := &Registry{workspace: ws, activeProject: "go-project"}

	const line = "/* ── Panel tab bar (Problems / Output) ── */"
	path := filepath.Join(ws.rootAbs, "go-project", "utf8.css")
	if err := os.WriteFile(path, []byte(line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res := r.runShell(`powershell -NoProfile -Command "Get-Content utf8.css"`, "go-project")
	if res.Error != "" {
		t.Fatalf("command failed: %s output=%q", res.Error, res.Output)
	}
	if !strings.Contains(res.Output, line) {
		t.Errorf("UTF-8 content was mangled:\n got: %q\nwant: %q", res.Output, line)
	}
}
