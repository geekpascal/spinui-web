package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"spinui/internal/paths"
)

func writePythonProject(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestDetectPythonServerFindsFlaskEntry(t *testing.T) {
	t.Parallel()

	// The shape of the project in the bug report: a Flask app in run.py, which
	// earlier detection did not consider an entry point at all.
	root := writePythonProject(t, map[string]string{
		"run.py":           "from flask import Flask\napp = Flask(__name__)\n",
		"requirements.txt": "flask\n",
		"index.html":       "<h1>hi</h1>",
	})

	framework, entry := detectPythonServer(root)
	if framework != "flask" || entry != "run.py" {
		t.Errorf("detected (%q, %q), want (flask, run.py)", framework, entry)
	}
}

func TestDetectPythonServerPrefersDjangoManage(t *testing.T) {
	t.Parallel()

	root := writePythonProject(t, map[string]string{
		"manage.py": "import django\n",
		"app.py":    "from flask import Flask\n",
	})

	framework, entry := detectPythonServer(root)
	if framework != "django" || entry != "manage.py" {
		t.Errorf("detected (%q, %q), want (django, manage.py)", framework, entry)
	}
}

func TestDetectPythonServerIgnoresProjectsWithNoEntry(t *testing.T) {
	t.Parallel()

	// requirements.txt naming a framework is a hint, not something runnable.
	root := writePythonProject(t, map[string]string{"requirements.txt": "flask\n"})
	if framework, entry := detectPythonServer(root); entry != "" {
		t.Errorf("detected (%q, %q), want no entry", framework, entry)
	}
}

func TestPythonProjectGetsALivePreview(t *testing.T) {
	t.Parallel()

	root := writePythonProject(t, map[string]string{
		"run.py":     "from flask import Flask\napp = Flask(__name__)\n",
		"index.html": "<h1>hi</h1>",
	})

	plan := detectPreviewModeAtRoot("test-session", "iopo", root)
	if plan.Mode != PreviewModePyDev {
		t.Fatalf("mode = %s, want %s", plan.Mode, PreviewModePyDev)
	}
	if !plan.CanDevPreview || !shouldUseLivePreview(plan) {
		t.Error("a Python app with an entry script should start a live preview")
	}
	// index.html sitting next to it must not be served as if it were the app.
	if plan.AllowStaticFallback {
		t.Error("static fallback would render the template instead of the running app")
	}
	if plan.DevEntry != "run.py" || plan.DevKind != "python" {
		t.Errorf("plan entry/kind = %q/%q, want run.py/python", plan.DevEntry, plan.DevKind)
	}
}

func TestPythonProjectDoesNotFallBackToALooseTemplate(t *testing.T) {
	// Not parallel: it installs a temporary data root for the whole process.
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())

	sessionID, project := "sess", "server-starter"
	sessionDir, err := paths.SessionDir(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(sessionDir, project)

	// template.html is a server-side template, not the site. Serving it as the
	// preview would show raw "$message" placeholders instead of the rendered
	// page, so a Python project must resolve to its live server or to nothing.
	writeProjectFile(t, root, "server.py", "from http.server import HTTPServer\n")
	writeProjectFile(t, root, "template.html", "<h1>$message</h1>")
	writeProjectFile(t, root, "README.md", "# server-starter")

	plan := detectPreviewMode(sessionID, project)
	if plan.Mode != PreviewModePyDev {
		t.Fatalf("mode = %s, want %s", plan.Mode, PreviewModePyDev)
	}
	if plan.StaticEntry != "" || plan.AllowStaticFallback {
		t.Errorf("plan offers a static fallback (%q) but the template is not the site", plan.StaticEntry)
	}

	// The guard that matters: entry resolution must refuse rather than hand
	// back whatever HTML happens to be lying around.
	if entry, err := resolvePreviewEntry(sessionID, project, "index.html"); err == nil {
		t.Errorf("resolvePreviewEntry returned %q, want a refusal for a live Python app", entry)
	}

	// Explicitly opening the template is still allowed — that is the user
	// asking to look at the file, not at the site.
	if entry, err := resolvePreviewEntry(sessionID, project, "template.html"); err != nil || entry != "template.html" {
		t.Errorf("explicit template.html = (%q, %v), want it served as requested", entry, err)
	}
}

func TestBuildPythonDevCommandPinsThePort(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	cases := []struct {
		framework string
		entry     string
		want      string
	}{
		{"django", "manage.py", "manage.py runserver 127.0.0.1:7777"},
		{"flask", "run.py", "-m flask --app run run --host 127.0.0.1 --port 7777"},
		{"fastapi", "main.py", "-m uvicorn main:app --host 127.0.0.1 --port 7777"},
	}
	for _, tc := range cases {
		got := buildPythonDevCommand(root, tc.framework, tc.entry, 7777)
		if !strings.Contains(got, tc.want) {
			t.Errorf("%s command = %q, want it to contain %q", tc.framework, got, tc.want)
		}
		if !pythonCommandPinsPort(tc.framework) {
			t.Errorf("%s pins its port, so it must not also adopt one from output", tc.framework)
		}
	}

	// An unrecognised script is run as-is and has to announce its own port.
	plain := buildPythonDevCommand(root, "python", "run.py", 7777)
	if !strings.Contains(plain, "-u run.py") {
		t.Errorf("plain command = %q, want an unbuffered script run", plain)
	}
	if pythonCommandPinsPort("python") {
		t.Error("a plain script chooses its own port, so its port must be adopted from output")
	}
}

func TestDevServerAdoptsAnnouncedPort(t *testing.T) {
	t.Parallel()

	// Flask prints "Running on http://127.0.0.1:5000" — for a script we could
	// not assign a port to, that line is how the preview finds it.
	entry := &devServerEntry{port: 41000, adoptsPort: true}
	match := localURLPortPattern.FindStringSubmatch(" * Running on http://127.0.0.1:5000")
	if match == nil {
		t.Fatal("the startup banner should yield a port")
	}
	if !entry.adoptPort(5000) || entry.livePort() != 5000 {
		t.Errorf("port = %d, want the announced 5000", entry.livePort())
	}

	// A server we did pin must not be moved by a banner echoing a default.
	pinned := &devServerEntry{port: 41000}
	if pinned.adoptPort(5000) || pinned.livePort() != 41000 {
		t.Errorf("pinned port = %d, want it to stay at 41000", pinned.livePort())
	}
}
