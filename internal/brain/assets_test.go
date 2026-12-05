package brain

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, root, rel string, data []byte) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// assetProject is a small site: a page that shows a hero image and a logo,
// a stylesheet with a font file, an image nothing uses, and files the
// inventory should skip.
func assetProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, dir, "index.html", []byte(`<!doctype html>
<link href="https://fonts.googleapis.com/css2?family=Inter:wght@400;700&family=Space+Grotesk&display=swap" rel="stylesheet">
<script src="https://unpkg.com/lucide@latest"></script>
<link rel="stylesheet" href="styles.css">
<img src="img/hero.png" alt="">
<img src="./assets/logo.svg" alt="Acme">
<img src="https://images.unsplash.com/photo-1501?w=1200" alt="">
<img src="https://picsum.photos/400/300" alt="">`))
	writeFile(t, dir, "styles.css", []byte(`@font-face { font-family: Inter; src: url(fonts/inter.woff2) format("woff2"); }`))
	writeFile(t, dir, "img/hero.png", pngOf(t, 64, 32))
	writeFile(t, dir, "img/old-banner.png", pngOf(t, 8, 8))
	writeFile(t, dir, "assets/logo.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 40"><path d="M0 0h1"/></svg>`))
	writeFile(t, dir, "fonts/inter.woff2", []byte("wOF2 not really"))
	writeFile(t, dir, "node_modules/pkg/big.png", pngOf(t, 4, 4))
	writeFile(t, dir, ".git/ignored.png", pngOf(t, 4, 4))
	return dir
}

func TestScanInventoryListsAssetsWhereTheyAreUsedAndWhatTheWebSupplies(t *testing.T) {
	inv := ScanInventory(assetProject(t))

	byPath := map[string]Asset{}
	for _, a := range inv.Assets {
		byPath[a.Path] = a
	}
	if len(byPath) != 4 {
		t.Fatalf("want the 4 project assets (not node_modules or .git), got %+v", inv.Assets)
	}
	hero := byPath["img/hero.png"]
	if hero.Kind != "image" || hero.Width != 64 || hero.Height != 32 || strings.Join(hero.UsedIn, ",") != "index.html" {
		t.Errorf("hero.png = %+v, want a 64×32 image used in index.html", hero)
	}
	logo := byPath["assets/logo.svg"]
	if logo.Kind != "logo" || logo.Width != 120 || logo.Height != 40 || strings.Join(logo.UsedIn, ",") != "index.html" {
		t.Errorf("logo.svg = %+v, want a 120×40 logo used in index.html", logo)
	}
	if font := byPath["fonts/inter.woff2"]; font.Kind != "font" || strings.Join(font.UsedIn, ",") != "styles.css" {
		t.Errorf("inter.woff2 = %+v, want a font used in styles.css", font)
	}
	if old := byPath["img/old-banner.png"]; len(old.UsedIn) != 0 {
		t.Errorf("old-banner.png should be unused, got %+v", old)
	}
	if got := strings.Join(inv.Fonts, "|"); got != "Inter (Google Fonts)|Space Grotesk (Google Fonts)" {
		t.Errorf("web fonts = %q", got)
	}
	if got := strings.Join(inv.IconSets, "|"); got != "Lucide" {
		t.Errorf("icon sets = %q", got)
	}
	if got := strings.Join(inv.RemoteImages, "|"); got != "images.unsplash.com ×1|picsum.photos ×1" {
		t.Errorf("remote images = %q", got)
	}

	md := inv.Markdown()
	for _, want := range []string{
		"## Asset Inventory",
		"4 asset files · 1 not used by any page, style or script",
		"| `img/hero.png` | image · 64×32 |",
		"| `img/old-banner.png` | image · 8×8 | ",
		"| — |",
		"**Web fonts:** Inter (Google Fonts), Space Grotesk (Google Fonts)",
		"**Icon sets:** Lucide",
		"**Images from the web:** images.unsplash.com ×1, picsum.photos ×1",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("the inventory lacks %q:\n%s", want, md)
		}
	}
	if !strings.HasPrefix(md, inventoryStart) || !strings.HasSuffix(md, inventoryEnd) {
		t.Errorf("the inventory isn't between its markers:\n%s", md)
	}
}

func TestWebPAndSVGSizes(t *testing.T) {
	// VP8X: width-1 and height-1 as 24-bit little-endian numbers at 24 and 27.
	vp8x := append([]byte("RIFF\x00\x00\x00\x00WEBPVP8X"), make([]byte, 14)...)
	vp8x[24], vp8x[25] = 0x3f, 0x01 // 320-1
	vp8x[27], vp8x[28] = 0xef, 0x00 // 240-1
	if w, h := webpSize(vp8x); w != 320 || h != 240 {
		t.Errorf("VP8X size = %d×%d, want 320×240", w, h)
	}
	if w, h := webpSize([]byte("RIFF\x00\x00\x00\x00WAVEfmt \x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00")); w != 0 || h != 0 {
		t.Errorf("a WAV file read as a WebP of %d×%d", w, h)
	}
	cases := map[string][2]int{
		`<svg width="24" height="24" viewBox="0 0 48 48">`:   {24, 24},
		`<svg viewBox="0, 0, 1440, 900" xmlns="x">`:          {1440, 900},
		`<?xml version="1.0"?><svg width="100%" height="1">`: {0, 0},
		`<svg>`: {0, 0},
	}
	for svg, want := range cases {
		if w, h := svgSize([]byte(svg)); w != want[0] || h != want[1] {
			t.Errorf("svgSize(%q) = %d×%d, want %d×%d", svg, w, h, want[0], want[1])
		}
	}
}

func TestRefreshAssetInventoryKeepsTheRulesAndRewritesOnlyItsPart(t *testing.T) {
	dir := assetProject(t)

	// No brain folder: the project hasn't opted in, so nothing is written.
	if changed, err := RefreshAssetInventory(dir); err != nil || changed {
		t.Fatalf("without .spinui/ the refresh wrote (changed=%v, err=%v)", changed, err)
	}
	if _, err := os.Stat(filepath.Join(dir, DirName)); !os.IsNotExist(err) {
		t.Fatalf("the refresh made .spinui/ (stat: %v)", err)
	}

	// A brain without assets.md gets one, with the intro and the inventory.
	if err := os.MkdirAll(filepath.Join(dir, DirName), 0o755); err != nil {
		t.Fatal(err)
	}
	if changed, err := RefreshAssetInventory(dir); err != nil || !changed {
		t.Fatalf("first refresh: changed=%v, err=%v", changed, err)
	}
	doc, err := Read(dir, "assets")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(doc.Content, "# Asset DNA\n\n"+assetsIntro) || !strings.Contains(doc.Content, "`img/hero.png`") {
		t.Fatalf("new assets.md:\n%s", doc.Content)
	}
	if HasAssetRules(doc.Content) {
		t.Error("an assets.md SpinUI started has no rules of the project's own")
	}

	// Nothing changed in the project, so nothing is written.
	if changed, err := RefreshAssetInventory(dir); err != nil || changed {
		t.Fatalf("second refresh: changed=%v, err=%v", changed, err)
	}

	// The project writes its rules; a new asset arrives. The rules stay, and
	// the inventory is replaced, not added again.
	rules := "# Asset DNA\n\n## Icon System\nLibrary: Lucide, 1.5px stroke, 20px in buttons.\n"
	if _, err := Write(dir, "assets", withInventory(rules, doc.Content[strings.Index(doc.Content, inventoryStart):])); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "img/team.jpg", nil)
	if changed, err := RefreshAssetInventory(dir); err != nil || !changed {
		t.Fatalf("refresh after a new asset: changed=%v, err=%v", changed, err)
	}
	doc, _ = Read(dir, "assets")
	if !strings.HasPrefix(doc.Content, rules) {
		t.Errorf("the project's rules moved or changed:\n%s", doc.Content)
	}
	if n := strings.Count(doc.Content, inventoryStart); n != 1 {
		t.Errorf("the inventory appears %d times:\n%s", n, doc.Content)
	}
	if !strings.Contains(doc.Content, "`img/team.jpg`") || !strings.Contains(doc.Content, "5 asset files") {
		t.Errorf("the inventory misses the new asset:\n%s", doc.Content)
	}
	if !HasAssetRules(doc.Content) || !strings.Contains(AssetRules(doc.Content), "1.5px stroke") || strings.Contains(AssetRules(doc.Content), "Asset Inventory") {
		t.Errorf("AssetRules = %q", AssetRules(doc.Content))
	}

	// The digest the agent reads carries the inventory with the rules.
	if digest := Digest(dir, "swap the hero image and icons"); !strings.Contains(digest, ".spinui/assets.md") || !strings.Contains(digest, "img/team.jpg") {
		t.Errorf("the digest lacks the asset DNA:\n%.600s", digest)
	}
}

func TestRefreshSkipsAProjectWithNoAssets(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "index.html", []byte("<h1>Hello</h1>"))
	if err := os.MkdirAll(filepath.Join(dir, DirName), 0o755); err != nil {
		t.Fatal(err)
	}
	if changed, err := RefreshAssetInventory(dir); err != nil || changed {
		t.Fatalf("a project with no assets got an assets.md (changed=%v, err=%v)", changed, err)
	}
}

func TestOldIconsDocMovesToAssets(t *testing.T) {
	dir := t.TempDir()
	old := "# Icons\nLibrary: Phosphor, regular weight\n"
	writeFile(t, dir, ".spinui/icons.md", []byte(old))

	doc, err := Read(dir, "icons")
	if err != nil {
		t.Fatal(err)
	}
	if doc.Spec.Key != "assets" || !doc.Exists || doc.Content != strings.TrimSpace(old) && doc.Content != old {
		t.Fatalf("reading icons gave %+v", doc)
	}
	if _, err := os.Stat(filepath.Join(dir, DirName, "icons.md")); !os.IsNotExist(err) {
		t.Errorf("icons.md is still there (stat: %v)", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, DirName, "assets.md"))
	if err != nil || string(data) != old {
		t.Errorf("assets.md = %q (err %v), want the old icons.md as it was", data, err)
	}

	// When both exist, assets.md is the doc and icons.md is left alone.
	writeFile(t, dir, ".spinui/icons.md", []byte("# Icons\nolder notes\n"))
	if doc, _ := Read(dir, "assets"); !strings.Contains(doc.Content, "Phosphor") {
		t.Errorf("assets.md lost to an icons.md beside it: %q", doc.Content)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, DirName, "icons.md")); !strings.Contains(string(data), "older notes") {
		t.Errorf("icons.md beside assets.md was changed: %q", data)
	}

	// The status lists assets.md once, under its new name.
	status := StatusMarkdown(dir, nil)
	if !strings.Contains(status, "assets.md") || strings.Contains(status, "icons.md") {
		t.Errorf("status:\n%s", status)
	}
}
