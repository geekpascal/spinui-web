package cli

import (
	"io"
	"os"
	"strings"
	"testing"
)

// A mistyped or unknown command must not start a paid agent run.
func TestUnknownWordIsNotRunAsATask(t *testing.T) {
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	t.Chdir(t.TempDir())
	for _, args := range [][]string{{"updaet"}, {"upgrade-everything", "--check"}, {"fix", "the", "bug"}} {
		r, w, _ := os.Pipe()
		stderr := os.Stderr
		os.Stderr = w
		code := Run(args)
		w.Close()
		os.Stderr = stderr
		out, _ := io.ReadAll(r)
		if code != 2 || !strings.Contains(string(out), "unknown command") || !strings.Contains(string(out), "spinui run") {
			t.Fatalf("Run(%q) = %d, stderr %q", args, code, out)
		}
	}
}
