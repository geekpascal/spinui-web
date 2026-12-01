package cli

import (
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"spinui/internal/agent"
)

// spinui run prints each finished tool in the same words as the TUI.
func TestCLIToolLineMatchesTUIWording(t *testing.T) {
	const project = "spinui-web"
	for _, tc := range []struct {
		e    agent.Event
		took time.Duration
		want string
	}{
		{agent.Event{Name: "read_file", Args: `{"path":"spinui-web/README.md"}`, Output: "a\nb\n"}, 0, "● Read README.md · 2 lines"},
		{agent.Event{Name: "list_dir", Args: `{"path":"spinui-web/internal"}`, Output: "[dir] tui\n[dir] cli"}, 0, "● Listed internal/ · 2 items"},
		{agent.Event{Name: "run_command", Args: `{"command":"go test ./..."}`}, 4200 * time.Millisecond, "● Ran go test ./... · exit 0 · 4.2s"},
		{agent.Event{Name: "run_command", Args: `{"command":"go vet ./..."}`, Error: "exit status 1"}, 0, "✗ Run go vet ./... · exit 1"},
		{agent.Event{Name: "edit_file", Args: `{"path":"spinui-web/app.go"}`, Change: "modified", LinesAdded: 3, LinesRemoved: 1}, 0, "● Edited app.go +3 −1"},
		{agent.Event{Name: "write_file", Args: `{"path":"spinui-web/index.html"}`, Change: "created", LinesAdded: 161}, 0, "● Created index.html +161"},
		{agent.Event{Name: "run_command", Args: `{"command":"rm -rf build"}`, Error: "command declined by user"}, 0, "○ Run rm -rf build · skipped"},
	} {
		if got := ansi.Strip(cliToolLine(tc.e, project, tc.took)); got != tc.want {
			t.Errorf("cliToolLine(%s) = %q, want %q", tc.e.Name, got, tc.want)
		}
	}
}
