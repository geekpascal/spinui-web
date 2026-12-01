package agent

import (
	"testing"

	"spinui/internal/tools"
)

// A command that fails with output came back with no error (the model reads the
// output), so every UI showed it as a success. The event now says it failed.
func TestFailedCommandEventIsAnError(t *testing.T) {
	failed := toolResultEvent(1, "run_command", `{"command":"go test ./..."}`,
		tools.Result{Output: "--- FAIL: TestX", ExitCode: 1}, FileChange{})
	if failed.Error != "exit status 1" || failed.ExitCode != 1 || failed.Output == "" {
		t.Errorf("failed command event = %+v", failed)
	}
	ok := toolResultEvent(1, "run_command", `{"command":"go test ./..."}`,
		tools.Result{Output: "ok  pkg"}, FileChange{})
	if ok.Error != "" || ok.ExitCode != 0 {
		t.Errorf("passing command event = %+v", ok)
	}
	// Other tools are unchanged.
	other := toolResultEvent(1, "read_file", `{"path":"a"}`, tools.Result{Output: "x"}, FileChange{})
	if other.Error != "" {
		t.Errorf("read_file event = %+v", other)
	}
}
