package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"spinui/internal/agent"
)

func TestFanOutUsesPlainEnglishInspectLabelAndSummary(t *testing.T) {
	if got := toolLabel("fan_out"); got != "Inspect" {
		t.Fatalf("toolLabel(fan_out) = %q, want Inspect", got)
	}
	args := `{"calls":[{"tool":"read_file","args":{"path":"internal/app.go"}},{"tool":"read_file","args":{"path":"web/index.html"}}]}`
	detail := toolDetail("fan_out", args)
	if !strings.Contains(detail, "2 files") || !strings.Contains(detail, "app.go") || !strings.Contains(detail, "index.html") {
		t.Fatalf("toolDetail(fan_out) = %q, want plain-English file summary", detail)
	}
	verb := toolActivityVerb("fan_out", args)
	if !strings.HasPrefix(verb, "Inspecting ") {
		t.Fatalf("toolActivityVerb(fan_out) = %q, want Inspecting …", verb)
	}
}

func TestInlineDiffPreviewAndFilesSummaryRenderInTUI(t *testing.T) {
	m := newTestModel(t)
	m.runID, m.running = 1, true

	event(m, agent.Event{Type: "step", Step: 1})
	event(m, agent.Event{Type: "tool_call", Name: "edit_file", Args: `{"path":"src/app.go"}`})
	if !strings.Contains(m.currentActivity(), "Editing src/app.go") {
		t.Fatalf("activity = %q, want Editing src/app.go…", m.currentActivity())
	}
	event(m, agent.Event{
		Type:         "tool_result",
		Name:         "edit_file",
		Path:         "src/app.go",
		Change:       "modified",
		OldContent:   "func main() {\n\tprintln(\"old\")\n}\n",
		NewContent:   "func main() {\n\tprintln(\"new\")\n}\n",
		LinesAdded:   1,
		LinesRemoved: 1,
	})
	m.Update(runDoneMsg{run: m.runID, answer: "Updated main."})

	rendered := ansi.Strip(m.View())
	for _, want := range []string{
		"Edit",
		"src/app.go",
		`−   println("old")`,
		`+   println("new")`,
		"Files changed (1)",
		"M src/app.go",
		"+1",
		"−1",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered TUI missing %q:\n%s", want, rendered)
		}
	}
}
