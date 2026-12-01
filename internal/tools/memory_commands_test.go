package tools

import (
	"strings"
	"testing"

	"spinui/internal/memory"
)

func TestProjectCommandsCleanAndClassify(t *testing.T) {
	type want struct {
		role, command, dir string
		focused            bool
	}
	cases := []struct {
		line string
		want []want
	}{
		// Real entries from older memory files.
		{`go test ./internal/... 2>&1 | grep -v "^ok\|no test files" | head -20; echo "test-exit=$?"`,
			[]want{{"test", "go test ./internal/...", "", false}}},
		{`go vet ./... 2>&1 | tail -20; echo "exit=$?"`,
			[]want{{"lint", "go vet ./...", "", false}}},
		{`STRIPE_SECRET_KEY= STRIPE_WEBHOOK_SECRET= .venv/bin/python -m pytest -q -p no:warnings -p no:cacheprovider tests`,
			[]want{{"test", "STRIPE_SECRET_KEY= STRIPE_WEBHOOK_SECRET= .venv/bin/python -m pytest -q -p no:warnings -p no:cacheprovider tests", "", false}}},
		{`npm install pptxgenjs --no-fund --no-audit`, nil}, // one package, not the project's deps
		{`git ls-files | grep -c . ; echo '--- env tracked? ---'`, nil},

		{`cd web && npm run build && npm test`, []want{{"build", "npm run build", "web", false}, {"test", "npm test", "web", false}}},
		{`npm ci`, []want{{"install", "npm ci", "", false}}},
		{`pip install -r requirements.txt`, []want{{"install", "pip install -r requirements.txt", "", false}}},
		{`pip install requests`, nil},
		{`go test ./internal/tools/ -run TestX`, []want{{"test", "go test ./internal/tools/ -run TestX", "", true}}},
		{`go test -timeout 120s ./...`, []want{{"test", "go test -timeout 120s ./...", "", false}}},
		{`API_KEY=sk-live-123 npm test`, nil}, // never save a secret's value
		{`uv run pytest -k login`, []want{{"test", "uv run pytest -k login", "", true}}},
		{`npx tsc --noEmit`, []want{{"typecheck", "npx tsc --noEmit", "", false}}},
		{`cargo clippy -- -D warnings`, []want{{"lint", "cargo clippy -- -D warnings", "", false}}},
		{`make`, []want{{"build", "make", "", false}}},
		{`npm run dev &`, []want{{"run", "npm run dev", "", false}}},
		{`pnpm build`, []want{{"build", "pnpm build", "", false}}},
		{`bundle exec rspec spec/models/user_spec.rb`, []want{{"test", "bundle exec rspec spec/models/user_spec.rb", "", true}}},
		{`python manage.py runserver 8000`, []want{{"run", "python manage.py runserver 8000", "", false}}},
		{`echo hi; ls -la`, nil},
		{`cat > x.sh <<'EOF'` + "\ngo test ./...\nEOF", nil},
	}
	for _, c := range cases {
		got := projectCommands(c.line)
		if len(got) != len(c.want) {
			t.Errorf("%q: got %+v, want %+v", c.line, got, c.want)
			continue
		}
		for i, w := range c.want {
			g := got[i]
			if g.Role != w.role || g.Command != w.command || g.Dir != w.dir || g.Focused != w.focused {
				t.Errorf("%q [%d]: got %+v, want %+v", c.line, i, g, w)
			}
		}
	}
}

// Running the suite again counts a use instead of adding an entry, and a
// narrow run (one test) doesn't replace the command that runs them all.
func TestCommandsAreRememberedOncePerRole(t *testing.T) {
	reg, _ := newSandboxRegistry(t)
	reg.SetActiveProject("app")

	reg.captureCommands(`go test ./... 2>&1 | tail -5`, "app")
	reg.captureCommands(`go test ./... -count=1`, "app")
	reg.captureCommands(`go test ./internal/x/ -run TestOne`, "app")
	reg.captureCommands(`cd web && npm test`, "app")
	reg.captureCommands(`ls -la`, "app")

	store, err := reg.MemoryStoreFor("app")
	if err != nil {
		t.Fatal(err)
	}
	byKey := map[string]memory.Lesson{}
	for _, l := range store.All() {
		byKey[l.Key] = l
	}
	if len(byKey) != 2 {
		t.Fatalf("want 2 command entries, got %+v", byKey)
	}
	tests := byKey["command:test"]
	if tests.Uses != 3 || tests.Command != "go test ./... -count=1" || tests.Text != "Run the tests: `go test ./... -count=1`" || tests.Source != memory.SourceAuto {
		t.Fatalf("root test command: %+v", tests)
	}
	web := byKey["command:test@web"]
	if web.Command != "npm test" || web.Cwd != "web" || web.Uses != 1 {
		t.Fatalf("web test command: %+v", web)
	}
}

// Files from older versions are converted once: raw command lines become
// clean commands, inspection and one-off installs and failed edit anchors go,
// and notes stay.
func TestConvertLegacyLessons(t *testing.T) {
	old := []memory.Lesson{
		{Kind: "build-command", Text: `command "go vet ./... 2>&1 | tail -20; echo \"exit=$?\"" (cwd: spinui-web) succeeded`, Project: "spinui-web", Created: "2026-12-01T17:57:49Z"},
		{Kind: "build-command", Text: `command "go test ./internal/... 2>&1 | grep -v \"^ok\\|no test files\\\" | head -20; echo \"test-exit=$?\"" (cwd: spinui-web) succeeded`, Project: "spinui-web", Created: "2026-12-01T19:12:25Z"},
		{Kind: "build-command", Text: `command "go test ./... -count=1" (cwd: spinui-web) succeeded`, Project: "spinui-web", Created: "2026-12-01T19:30:00Z"},
		{Kind: "build-command", Text: `command "npm install pptxgenjs --no-fund --no-audit" (cwd: spinui-web/marketing/pitch) succeeded`, Project: "spinui-web"},
		{Kind: "edit-anchor", Text: "edit_file on app.go missed its anchor: matched 0 times (old_str: foo)", Project: "spinui-web"},
		{Kind: "convention", Text: "Tests live next to the code they cover.", Project: "spinui-web", Source: memory.SourceAgent},
		{Kind: "build-command", Text: "make deploy needs AWS_PROFILE set", Project: "spinui-web"}, // written by the agent, not a raw command line
	}
	got := convertLegacyLessons("spinui-web", old)
	var texts []string
	for _, l := range got {
		texts = append(texts, l.Kind+" | "+l.Text)
	}
	want := []string{
		"convention | Tests live next to the code they cover.",
		"build-command | make deploy needs AWS_PROFILE set",
		"command | Lint: `go vet ./...`",
		"command | Run the tests: `go test ./... -count=1`",
	}
	if strings.Join(texts, "\n") != strings.Join(want, "\n") {
		t.Fatalf("converted:\n%s\nwant:\n%s", strings.Join(texts, "\n"), strings.Join(want, "\n"))
	}
	for _, l := range got {
		if l.Key == "command:test" && (l.Uses != 2 || l.LastUsed != "2026-12-01T19:30:00Z") {
			t.Fatalf("merged test command: %+v", l)
		}
	}
	// Converting again changes nothing.
	if again := convertLegacyLessons("spinui-web", got); len(again) != len(got) {
		t.Fatalf("second conversion changed the list: %+v", again)
	}
}

func TestRememberUpdatesByKeyRefusesSecretsAndFeedsTheDigest(t *testing.T) {
	reg, _ := newSandboxRegistry(t)
	reg.SetActiveProject("app")

	res := runTool(t, reg, "remember", map[string]any{"kind": "preference", "key": "css", "text": "The user wants Tailwind."})
	if res.Error != "" || !strings.Contains(res.Output, "Remembered [preference]") {
		t.Fatalf("remember: %+v", res)
	}
	res = runTool(t, reg, "remember", map[string]any{"kind": "preferences", "key": "CSS", "text": "The user wants plain CSS, no Tailwind."})
	if res.Error != "" || !strings.Contains(res.Output, "Updated [preference]") {
		t.Fatalf("remember again with the same key: %+v", res)
	}
	if res := runTool(t, reg, "remember", map[string]any{"kind": "note", "text": "Use key sk-abcdefghijklmnopqrstuv for staging"}); res.Error == "" {
		t.Fatal("a secret was remembered")
	}
	runTool(t, reg, "remember", map[string]any{"kind": "gotcha", "text": "The dev server must run on port 5174 because 5173 is taken by the docs site."})

	store, _ := reg.MemoryStoreFor("app")
	notes := 0
	for _, l := range store.All() {
		if l.Kind != memory.KindCommand {
			notes++
			if l.Source != memory.SourceAgent {
				t.Fatalf("agent note source: %+v", l)
			}
		}
	}
	if notes != 2 {
		t.Fatalf("want 2 notes, got %d", notes)
	}

	text := "Always run the linter before committing."
	pinned := true
	you, _ := store.Put(memory.Lesson{Kind: "preference", Text: text, Source: memory.SourceYou, Project: "app"})
	if _, ok, _ := store.Update(you.ID, nil, &pinned); !ok {
		t.Fatal("update by id failed")
	}
	reg.captureCommands("go test ./...", "app")

	digest := reg.MemoryDigest("add a login page", 8)
	for _, want := range []string{"Commands that worked here:", "- test: `go test ./...`", "The user's notes (always follow these):", text} {
		if !strings.Contains(digest, want) {
			t.Errorf("digest lacks %q:\n%s", want, digest)
		}
	}
	if strings.Contains(digest, "Tailwind.") && !strings.Contains(digest, "no Tailwind") {
		t.Errorf("the replaced note is still in the digest:\n%s", digest)
	}
}
