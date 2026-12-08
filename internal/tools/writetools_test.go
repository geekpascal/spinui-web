package tools

import (
	"strings"
	"testing"
)

// write_file and append_file tell the model to write a long file in parts.
// They used to say large content was "auto-chunked server-side", which
// invited one huge call: that call is what the reply's output limit cuts off.
func TestWriteToolsSayToWriteLongFilesInParts(t *testing.T) {
	r := &Registry{}
	for _, tool := range []Tool{r.writeFileTool(), r.appendFileTool()} {
		for _, want := range []string{"under 6000 characters", "one part per reply", "half-written"} {
			if !strings.Contains(tool.Description, want) {
				t.Errorf("%s's description doesn't say %q", tool.Name, want)
			}
		}
		if strings.Contains(tool.Description, "auto-chunk") {
			t.Errorf("%s's description still says large content is chunked for it", tool.Name)
		}
	}
	if !strings.Contains(r.writeFileTool().Description, "append_file") {
		t.Error("write_file's description doesn't point at append_file for the rest")
	}
}
