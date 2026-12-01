package tools

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// outsideSetup gives the test its own home folder, SpinUI dirs and a registry
// with an open project "app".
func outsideSetup(t *testing.T) (home string, r *Registry) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("SPINUI_DATA_DIR", filepath.Join(home, "spinui-data"))
	t.Setenv("SPINUI_CONFIG_DIR", filepath.Join(home, ".config", "spinui"))
	r, err := NewRegistry("outside")
	if err != nil {
		t.Fatal(err)
	}
	root, err := r.ProjectAbsPath("app")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	r.SetActiveProject("app")
	return home, r
}

func put(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, r *Registry, name string, args map[string]any) Result {
	t.Helper()
	tool, ok := r.Get(name)
	if !ok {
		t.Fatalf("%s is not registered", name)
	}
	return tool.Execute(args)
}

func TestOutsideFileToolsAlwaysAsk(t *testing.T) {
	_, r := outsideSetup(t)
	for _, name := range []string{"import_file", "read_external_file"} {
		if !r.NeedsApproval(name, `{"source":"~/x","path":"~/x"}`) {
			t.Errorf("%s does not ask for approval", name)
		}
		if r.ApprovalLabel(name) != ExternalFilesLabel {
			t.Errorf("%s approval label = %q", name, r.ApprovalLabel(name))
		}
	}
}

func TestImportFileCopiesIntoTheProject(t *testing.T) {
	home, r := outsideSetup(t)
	put(t, filepath.Join(home, "Downloads", "hero.jpg"), "\xff\xd8\xff\xe0 jpeg bytes")

	title, detail := r.Describe("import_file", `{"source":"~/Downloads/hero.jpg","path":"public/hero.jpg"}`)
	if title != "Copy ~/Downloads/hero.jpg into this project" || !strings.HasPrefix(detail, "to app/public/hero.jpg") {
		t.Errorf("approval card = %q / %q", title, detail)
	}

	res := run(t, r, "import_file", map[string]any{"source": "~/Downloads/hero.jpg", "path": "public/hero.jpg"})
	if res.Error != "" {
		t.Fatalf("import failed: %s", res.Error)
	}
	root, _ := r.ProjectAbsPath("app")
	got, err := os.ReadFile(filepath.Join(root, "public", "hero.jpg"))
	if err != nil || string(got) != "\xff\xd8\xff\xe0 jpeg bytes" {
		t.Fatalf("copied file = %q, %v", got, err)
	}

	// No silent overwrite; overwrite: true replaces.
	put(t, filepath.Join(home, "Downloads", "hero.jpg"), "new")
	if res := run(t, r, "import_file", map[string]any{"source": "~/Downloads/hero.jpg", "path": "public/hero.jpg"}); !strings.Contains(res.Error, "already exists") {
		t.Errorf("second copy without overwrite: %+v", res)
	}
	if res := run(t, r, "import_file", map[string]any{"source": "~/Downloads/hero.jpg", "path": "public/hero.jpg", "overwrite": true}); res.Error != "" {
		t.Errorf("overwrite failed: %s", res.Error)
	}

	// A destination can't leave the project.
	if res := run(t, r, "import_file", map[string]any{"source": "~/Downloads/hero.jpg", "path": "../../escape.jpg"}); res.Error == "" {
		t.Error("import wrote outside the workspace")
	}
}

func TestOutsideFilesRefusePrivatePlaces(t *testing.T) {
	home, r := outsideSetup(t)
	private := map[string]string{
		".ssh/id_ed25519":                  "key",
		".aws/credentials":                 "key",
		"Projects/other/.env":              "SECRET=1",
		"Desktop/server.pem":               "key",
		"Library/Keychains/login.keychain": "x",
		".config/spinui/.env":              "DEEPSEEK_API_KEY=x",
		"spinui-data/sessions/a/chat.json": "{}",
		"Library/Application Support/Google/Chrome/Default/Cookies": "x",
	}
	for rel, content := range private {
		put(t, filepath.Join(home, rel), content)
		for _, name := range []string{"read_external_file", "import_file"} {
			res := run(t, r, name, map[string]any{"path": "~/" + rel, "source": "~/" + rel})
			if res.Error == "" {
				t.Errorf("%s read ~/%s", name, rel)
			}
		}
	}

	// A symlink can't point around the rules.
	link := filepath.Join(home, "Downloads", "notes.txt")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, ".ssh", "id_ed25519"), link); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	if res := run(t, r, "read_external_file", map[string]any{"path": "~/Downloads/notes.txt"}); res.Error == "" {
		t.Error("a symlink into ~/.ssh was read")
	}

	// Relative paths are refused; a template .env is fine.
	if res := run(t, r, "read_external_file", map[string]any{"path": "notes.txt"}); res.Error == "" {
		t.Error("a relative path was accepted")
	}
	put(t, filepath.Join(home, "Projects", "other", ".env.example"), "KEY=")
	if res := run(t, r, "read_external_file", map[string]any{"path": "~/Projects/other/.env.example"}); res.Error != "" {
		t.Errorf(".env.example refused: %s", res.Error)
	}
}

func TestReadExternalFileTextAndPaging(t *testing.T) {
	home, r := outsideSetup(t)
	put(t, filepath.Join(home, "Desktop", "brief.md"), "# Brief\n\nA café for night owls.")
	res := run(t, r, "read_external_file", map[string]any{"path": "~/Desktop/brief.md"})
	if res.Error != "" || !strings.Contains(res.Output, "A café for night owls.") || !strings.HasPrefix(res.Output, "~/Desktop/brief.md (text") {
		t.Fatalf("read = %+v", res)
	}

	put(t, filepath.Join(home, "Desktop", "long.txt"), strings.Repeat("x", 100))
	res = run(t, r, "read_external_file", map[string]any{"path": "~/Desktop/long.txt", "max_chars": float64(40)})
	if !strings.Contains(res.Output, "call read_external_file again with offset 40") {
		t.Errorf("no paging hint: %q", res.Output)
	}

	put(t, filepath.Join(home, "Desktop", "photo.png"), "\x89PNG\r\n\x1a\n\x00\x00")
	if res := run(t, r, "read_external_file", map[string]any{"path": "~/Desktop/photo.png"}); !strings.Contains(res.Error, "import_file") {
		t.Errorf("binary file: %+v", res)
	}
}

// minimalPDF builds a one-page PDF whose page draws text, with a correct
// cross-reference table.
func minimalPDF(text string) []byte {
	stream := fmt.Sprintf("BT /F1 24 Tf 72 720 Td (%s) Tj ET", text)
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	var b strings.Builder
	b.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, obj := range objects {
		offsets[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return []byte(b.String())
}

func TestReadExternalFilePDF(t *testing.T) {
	home, r := outsideSetup(t)
	path := filepath.Join(home, "Documents", "menu.pdf")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, minimalPDF("Espresso 3.50"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := run(t, r, "read_external_file", map[string]any{"path": "~/Documents/menu.pdf"})
	if res.Error != "" {
		t.Fatalf("pdf read failed: %s", res.Error)
	}
	if !strings.Contains(res.Output, "PDF, 1 page") || !strings.Contains(res.Output, "Espresso 3.50") {
		t.Errorf("pdf text = %q", res.Output)
	}

	// A damaged PDF is an error, not a crash.
	if err := os.WriteFile(path, []byte("%PDF-1.4\ngarbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	if res := run(t, r, "read_external_file", map[string]any{"path": "~/Documents/menu.pdf"}); res.Error == "" {
		t.Error("a damaged PDF read without error")
	}
}
