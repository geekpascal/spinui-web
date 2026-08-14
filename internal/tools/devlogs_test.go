package tools

import (
	"strings"
	"testing"
)

func TestReadDevLogsTool(t *testing.T) {
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	r, err := NewRegistry("devlogs")
	if err != nil {
		t.Fatal(err)
	}
	r.SetActiveProject("demo")
	r.SetPreviewLogs(func(project string, since int64) PreviewLogsSnapshot {
		if project != "demo" {
			t.Errorf("project = %q", project)
		}
		return PreviewLogsSnapshot{
			State: "ready",
			URL:   "http://127.0.0.1:4173/",
			Lines: []PreviewLogLine{
				{Seq: 1, Stream: "stdout", Text: "VITE ready"},
				{Seq: 2, Stream: "stderr", Text: "Failed to resolve import"},
			},
			NextSeq: 2,
		}
	})

	res := r.Run("read_dev_logs", `{"tail":80}`)
	if res.Error != "" {
		t.Fatal(res.Error)
	}
	for _, part := range []string{"ready", "http://127.0.0.1:4173/", "VITE ready", "Failed to resolve import"} {
		if !strings.Contains(res.Output, part) {
			t.Fatalf("missing %q in %q", part, res.Output)
		}
	}

	r.SetPreviewLogs(func(string, int64) PreviewLogsSnapshot {
		return PreviewLogsSnapshot{State: "stopped"}
	})
	res = r.Run("read_dev_logs", `{}`)
	if res.Error != "" {
		t.Fatal(res.Error)
	}
	if !strings.Contains(res.Output, "No preview/dev server") {
		t.Fatalf("stopped output = %q", res.Output)
	}
}
