package tui

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// A 1×1 PNG.
var tinyPNG = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0x0d, 'I', 'H', 'D', 'R', 0, 0, 0, 1, 0, 0, 0, 1, 8, 6, 0, 0, 0, 0x1f, 0x15, 0xc4, 0x89}

func writeImage(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, tinyPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSplitPathsAsTerminalsPasteThem(t *testing.T) {
	got := splitPaths(`'/a b/one.png' "/c d/two.jpg" file:///tmp/four.webp`)
	want := []string{"/a b/one.png", "/c d/two.jpg", "/tmp/four.webp"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q, want %q", got, want)
	}
	if runtime.GOOS != "windows" {
		if got := splitPaths(`/Users/me/Screen\ Shot\ 1.png`); len(got) != 1 || got[0] != "/Users/me/Screen Shot 1.png" {
			t.Fatalf("escaped spaces: %q", got)
		}
	}
}

func TestDroppingImagesAttachesThem(t *testing.T) {
	m := newTestModel(t)
	dir := t.TempDir()
	one := writeImage(t, dir, "Screen Shot 1.png")
	two := writeImage(t, dir, "diagram.png")

	pasted := "'" + one + "' '" + two + "'"
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(pasted), Paste: true})
	typeText(m, "what's wrong here?")
	if got := m.input.Value(); got != "[Image #1] [Image #2] what's wrong here?" || len(m.images) != 2 {
		t.Fatalf("box %q with %d images", got, len(m.images))
	}
	imgs := storedImages(m.input.Value(), m.images)
	if len(imgs) != 2 || imgs[0].Path != "Screen Shot 1.png" || !strings.HasPrefix(imgs[1].DataURL, "data:image/png;base64,iVBORw0KGgo") {
		t.Fatalf("images for the model: %+v", imgs)
	}

	// Pasting ordinary text, or a path that isn't an image, stays text.
	m.input.Reset()
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/etc/hosts and more"), Paste: true})
	if m.input.Value() != "/etc/hosts and more" || len(m.images) != 2 {
		t.Fatalf("plain paste: box %q, %d images", m.input.Value(), len(m.images))
	}
}

func TestTypedImagePathsAttachAndSlashCommandsDont(t *testing.T) {
	m := newTestModel(t)
	path := writeImage(t, t.TempDir(), "logo.png")
	if got := m.attachTypedPaths("make it look like " + path + " please"); got != "make it look like [Image #1] please" {
		t.Fatalf("got %q", got)
	}
	spaced := writeImage(t, t.TempDir(), "Screen Shot 2.png")
	if got := m.attachTypedPaths("'" + spaced + "' what is this?"); got != "[Image #2] what is this?" {
		t.Fatalf("a quoted path with spaces: got %q", got)
	}
	if got := m.attachTypedPaths("optimise logo.png in the repo"); got != "optimise logo.png in the repo" || len(m.images) != 2 {
		t.Fatalf("a bare file name should stay text: %q", got)
	}
	if !isCommand("/model claude") || isCommand(path+" what is this") || isCommand("hello /model") {
		t.Fatal("isCommand: /model is a command, a path at the start isn't")
	}
}

func TestImagesNeedAModelThatCanSeeThem(t *testing.T) {
	m := newTestModel(t)
	if err := m.sess.SetModel("deepseek", "deepseek-v4-pro"); err != nil { // can't see images
		t.Fatal(err)
	}
	path := writeImage(t, t.TempDir(), "shot.png")
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(path), Paste: true})
	typeText(m, "describe this")
	m.Update(key("enter"))
	if m.running || len(m.blocks) == 0 || !strings.Contains(view(m), "can't see images") {
		t.Fatalf("expected a can't-see-images error, running=%v:\n%s", m.running, view(m))
	}
	if m.input.Value() != "[Image #1] describe this" {
		t.Fatalf("the message should stay in the box, got %q", m.input.Value())
	}
}

func TestAppleScriptClipboardPNG(t *testing.T) {
	data, err := parseAppleScriptPNG("«data PNGf89504E470D0A1A0A»\n")
	if err != nil || string(data) != "\x89PNG\r\n\x1a\n" {
		t.Fatalf("got %q, %v", data, err)
	}
	if _, err := parseAppleScriptPNG("some text"); err == nil {
		t.Fatal("text on the clipboard isn't an image")
	}
}
