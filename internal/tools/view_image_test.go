package tools

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestViewImageInTheProject(t *testing.T) {
	_, r := outsideSetup(t)
	root, _ := r.ProjectAbsPath("app")
	if err := os.MkdirAll(filepath.Join(root, "public"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "public", "hero.png"), pngBytes(t, 32, 18), 0o644); err != nil {
		t.Fatal(err)
	}
	if r.NeedsApproval("view_image", `{"path":"public/hero.png"}`) {
		t.Error("an image in the project asks for approval")
	}
	res := run(t, r, "view_image", map[string]any{"path": "public/hero.png"})
	if res.Error != "" {
		t.Fatalf("view failed: %s", res.Error)
	}
	if !strings.Contains(res.Output, "PNG, 32×18") || len(res.Images) != 1 {
		t.Fatalf("result = %q, %d images", res.Output, len(res.Images))
	}
	if img := res.Images[0]; img.MimeType != "image/png" || !strings.HasPrefix(img.DataURL, "data:image/png;base64,") {
		t.Errorf("image = %+v", img.MimeType)
	}
}

func TestViewImageElsewhere(t *testing.T) {
	home, r := outsideSetup(t)
	put(t, filepath.Join(home, "Desktop", "mockup.png"), string(pngBytes(t, 4, 4)))
	if !r.NeedsApproval("view_image", `{"path":"~/Desktop/mockup.png"}`) {
		t.Error("an image outside the project doesn't ask for approval")
	}
	if title, _ := r.Describe("view_image", `{"path":"~/Desktop/mockup.png"}`); title != "Look at ~/Desktop/mockup.png" {
		t.Errorf("approval title = %q", title)
	}
	if res := run(t, r, "view_image", map[string]any{"path": "~/Desktop/mockup.png"}); res.Error != "" || len(res.Images) != 1 {
		t.Errorf("outside view = %+v", res.Error)
	}

	// Private places stay refused.
	put(t, filepath.Join(home, ".ssh", "key.png"), string(pngBytes(t, 2, 2)))
	if res := run(t, r, "view_image", map[string]any{"path": "~/.ssh/key.png"}); res.Error == "" {
		t.Error("an image in ~/.ssh was shown")
	}
	// Not an image, and SVG.
	put(t, filepath.Join(home, "Desktop", "notes.txt"), "hello")
	if res := run(t, r, "view_image", map[string]any{"path": "~/Desktop/notes.txt"}); !strings.Contains(res.Error, "isn't a PNG") {
		t.Errorf("text file: %+v", res)
	}
	put(t, filepath.Join(home, "Desktop", "logo.svg"), "<svg/>")
	if res := run(t, r, "view_image", map[string]any{"path": "~/Desktop/logo.svg"}); !strings.Contains(res.Error, "read_file") {
		t.Errorf("svg: %+v", res)
	}
}
