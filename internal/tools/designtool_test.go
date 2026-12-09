package tools

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// Every URL the assets guidance hands out was checked against the live host.
// If one of these dies the same way source.unsplash.com did, generated apps
// silently ship broken images — so the hosts are pinned here deliberately.
func TestDesignAssetsOffersOnlyLiveHosts(t *testing.T) {
	guidance := designGuidance("assets", "plain-html", "", "")

	for _, host := range []string{
		"picsum.photos",
		"api.dicebear.com",
		"ui-avatars.com",
		"transparenttextures.com",
		"placehold.co",
	} {
		if !strings.Contains(guidance, host) {
			t.Errorf("assets guidance is missing %s", host)
		}
	}

	if !strings.Contains(guidance, "source.unsplash.com is DISCONTINUED") {
		t.Error("assets guidance must warn that source.unsplash.com is dead")
	}
	if strings.Contains(guidance, "https://source.unsplash.com") {
		t.Error("assets guidance must never hand out a source.unsplash.com URL")
	}
}

func TestDesignAssetsAliases(t *testing.T) {
	want := designGuidance("assets", "", "", "")
	for _, alias := range []string{"images", "media"} {
		if got := designGuidance(alias, "", "", ""); got != want {
			t.Errorf("aspect %q should return the assets guidance", alias)
		}
	}
}

func TestDesignToolAdvertisesAssets(t *testing.T) {
	r := &Registry{}
	tool := r.DesignTool()
	if !strings.Contains(tool.Description, "assets") {
		t.Error("tool description should point models at aspect='assets'")
	}
	params, _ := tool.Parameters["properties"].(map[string]any)
	aspect, _ := params["aspect"].(map[string]any)
	desc, _ := aspect["description"].(string)
	if !strings.Contains(desc, "'assets'") {
		t.Error("aspect enum description should list 'assets'")
	}
}

// The chat-wallpaper case from the WhatsApp-clone report: the model drew its
// own background instead of using a tile, because nothing told it a tile URL
// existed. The recipe has to be in the guidance, not just the host name.
func TestDesignAssetsCoversRepeatingBackgrounds(t *testing.T) {
	guidance := designGuidance("assets", "", "", "")
	if !strings.Contains(guidance, "background-repeat: repeat") {
		t.Error("assets guidance should show the tiling background recipe")
	}
	if !regexp.MustCompile(`transparenttextures\.com/patterns/\w+\.png`).MatchString(guidance) {
		t.Error("assets guidance should include a concrete pattern URL")
	}
}

// newDesignProject opens an empty project "studio" in a fresh registry and
// returns the registry and the project's .spinui folder.
func newDesignProject(t *testing.T) (*Registry, string) {
	t.Helper()
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	reg, err := NewRegistry("design-tool-test-" + t.Name())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(reg.WorkspaceRoot()) })
	projDir, err := reg.ProjectAbsPath("studio")
	if err != nil {
		t.Fatal(err)
	}
	brainDir := filepath.Join(projDir, ".spinui")
	if err := os.MkdirAll(brainDir, 0o755); err != nil {
		t.Fatal(err)
	}
	reg.SetActiveProject("studio")
	return reg, brainDir
}

func writeBrainDoc(t *testing.T, brainDir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(brainDir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runDesignTool(t *testing.T, reg *Registry, args string) string {
	t.Helper()
	res := reg.Run("design_tool", args)
	if res.Error != "" {
		t.Fatalf("design_tool %s: %s", args, res.Error)
	}
	return res.Output
}

// A project that has chosen its design gets that design first, and the
// generic guidance after it, labelled as generic, so a generic palette can't
// quietly replace the project's own.
func TestDesignToolPutsTheProjectsDesignFirst(t *testing.T) {
	reg, brainDir := newDesignProject(t)
	writeBrainDoc(t, brainDir, "design.md", "# Design DNA\nPrimary: 152 60% 38%\nFont: Fraunces\n")

	for _, aspect := range []string{"colors", "tokens", "full", "typography", "components"} {
		out := runDesignTool(t, reg, `{"aspect":"`+aspect+`"}`)
		if !strings.HasPrefix(out, "## This project's design: .spinui/design.md\n") {
			t.Fatalf("aspect %s should start with the project's design, got:\n%.300s", aspect, out)
		}
		palette := strings.Index(out, "Primary: 152 60% 38%")
		generic := strings.Index(out, "## Generic guidance (not specific to this project)")
		if palette < 0 || generic < 0 || palette > generic {
			t.Fatalf("aspect %s: the project's palette should come before the generic guidance (palette at %d, generic at %d)", aspect, palette, generic)
		}
		if want := designGuidance(aspect, "", "", ""); !strings.HasSuffix(out, want) {
			t.Fatalf("aspect %s: the generic guidance should follow in full", aspect)
		}
		if strings.Contains(out, "Don't make a new palette") {
			t.Fatalf("aspect %s shouldn't carry the redesign note", aspect)
		}
	}
}

// Asking for a new palette or a style kit in a project that already has one
// says to keep the project's design unless the user asked for a redesign.
func TestDesignToolWarnsBeforeANewPalette(t *testing.T) {
	reg, brainDir := newDesignProject(t)
	writeBrainDoc(t, brainDir, "design.md", "# Design DNA\nPrimary: 152 60% 38%\n")

	for _, args := range []string{
		`{"aspect":"profile","app":"Ledger — a budgeting app"}`,
		`{"aspect":"full","style":"playful"}`,
	} {
		out := runDesignTool(t, reg, args)
		if !strings.HasPrefix(out, "## This project's design: .spinui/design.md\n") {
			t.Fatalf("%s should start with the project's design", args)
		}
		if !strings.Contains(out, "Don't make a new palette or style kit unless the user asked for a redesign") {
			t.Fatalf("%s should say to keep the project's design", args)
		}
	}
}

// Icon and asset questions use assets.md (an old icons.md moves there), and
// design.md when it has no rules of its own.
func TestDesignToolUsesIconsDocForIcons(t *testing.T) {
	reg, brainDir := newDesignProject(t)
	writeBrainDoc(t, brainDir, "design.md", "# Design DNA\nIcons: Phosphor (regular)\n")

	out := runDesignTool(t, reg, `{"aspect":"icons"}`)
	if !strings.HasPrefix(out, "## This project's design: .spinui/design.md\n") || !strings.Contains(out, "Icons: Phosphor (regular)") {
		t.Fatalf("without assets.md, icons should fall back to design.md, got:\n%.300s", out)
	}

	// An assets.md with only the inventory SpinUI keeps still falls back.
	writeBrainDoc(t, brainDir, "assets.md", "# Asset DNA\n\nThe rules for this app's logo, icons, imagery and fonts go here, above the inventory.\n\n<!-- spinui:inventory — SpinUI keeps this part current from the project's files. Write the rules above it. -->\n## Asset Inventory\n\nNo asset files in the project yet.\n<!-- /spinui:inventory -->\n")
	if out := runDesignTool(t, reg, `{"aspect":"icons"}`); !strings.HasPrefix(out, "## This project's design: .spinui/design.md\n") {
		t.Fatalf("an assets.md with only the inventory should fall back to design.md, got:\n%.300s", out)
	}
	if err := os.Remove(filepath.Join(brainDir, "assets.md")); err != nil {
		t.Fatal(err)
	}

	writeBrainDoc(t, brainDir, "icons.md", "# Icons\nLibrary: Tabler, outline, 1.5px stroke\n")
	for _, aspect := range []string{"icons", "assets", "images", "media"} {
		out := runDesignTool(t, reg, `{"aspect":"`+aspect+`"}`)
		if !strings.HasPrefix(out, "## This project's design: .spinui/assets.md\n") || !strings.Contains(out, "Library: Tabler") {
			t.Fatalf("aspect %s should start with assets.md, got:\n%.300s", aspect, out)
		}
	}
	if _, err := os.Stat(filepath.Join(brainDir, "icons.md")); !os.IsNotExist(err) {
		t.Fatalf("the old icons.md should have moved to assets.md (stat: %v)", err)
	}

	if out := runDesignTool(t, reg, `{"aspect":"colors"}`); !strings.HasPrefix(out, "## This project's design: .spinui/design.md\n") {
		t.Fatalf("colours should still use design.md, got:\n%.300s", out)
	}
}

// Without a design doc, or without an open project, nothing changes.
func TestDesignToolUnchangedWithoutAProjectDesign(t *testing.T) {
	reg, brainDir := newDesignProject(t)
	writeBrainDoc(t, brainDir, "arch.md", "# Architecture\nStatic site.\n")
	writeBrainDoc(t, brainDir, "design.md", "   \n")

	for _, aspect := range []string{"colors", "icons", "profile", "full"} {
		want := designGuidance(aspect, "", "", "")
		if got := runDesignTool(t, reg, `{"aspect":"`+aspect+`"}`); got != want {
			t.Fatalf("aspect %s changed for a project with no design doc", aspect)
		}
	}

	reg.SetActiveProject("")
	if got := runDesignTool(t, reg, `{"aspect":"colors"}`); got != designGuidance("colors", "", "", "") {
		t.Fatal("guidance changed with no open project")
	}
}

// A long design doc is cut at a line break, and the cut says where the rest is.
func TestDesignToolCutsALongDesignDoc(t *testing.T) {
	reg, brainDir := newDesignProject(t)
	var long strings.Builder
	long.WriteString("# Design DNA\nPrimary: 152 60% 38%\n")
	for long.Len() < 3*projectDesignCapBytes {
		long.WriteString("- Spacing step — 8px rhythm, généreux\n")
	}
	writeBrainDoc(t, brainDir, "design.md", long.String())

	out := runDesignTool(t, reg, `{"aspect":"colors"}`)
	head := out[:strings.Index(out, "## Generic guidance")]
	if !strings.Contains(head, "Primary: 152 60% 38%") {
		t.Fatal("the start of the doc should be kept")
	}
	if !strings.Contains(head, `read the rest with project_brain(action="read", doc="design")`) {
		t.Fatal("a cut doc should say how to read the rest")
	}
	if len(head) > projectDesignCapBytes+1000 {
		t.Fatalf("the project's section is %d bytes, want about %d", len(head), projectDesignCapBytes)
	}
	if !utf8.ValidString(out) {
		t.Fatal("the cut split a character")
	}
}

func TestCutAtLineNeverSplitsACharacter(t *testing.T) {
	s := strings.Repeat("é", 100) // no line breaks, 2 bytes each
	got, cut := cutAtLine(s, 51)
	if !cut || !utf8.ValidString(got) || len(got) > 51 {
		t.Fatalf("cutAtLine(…, 51) = %d bytes, cut=%v, valid=%v", len(got), cut, utf8.ValidString(got))
	}
	if got, cut := cutAtLine("short", 51); got != "short" || cut {
		t.Fatalf("a short string should come back whole, got %q, %v", got, cut)
	}
}

// A "Sign up with Google" button got a drawn ring for Google's G, in the
// plan's mockup and on the page, because the guidance said to draw a mark.
// It has to name where real logos come from, for other companies and for the
// product itself, and say the plan's mockups use the same ones.
func TestDesignAssetsGivesRealLogos(t *testing.T) {
	guidance := designGuidance("assets", "", "", "")
	for _, want := range []string{
		"https://api.iconify.design/logos/google-icon.svg",
		"https://api.iconify.design/simple-icons/github.svg?color=%23ffffff",
		"Never draw another company's logo",
		".spinui/assets.md",
		"import_file",
		"mockups show the same logos as the code",
	} {
		if !strings.Contains(guidance, want) {
			t.Errorf("assets guidance is missing %q", want)
		}
	}
	for _, b := range brandLogos {
		if !strings.Contains(guidance, b.Brand+" "+b.Name) {
			t.Errorf("assets guidance doesn't name %s's logo (%s)", b.Brand, b.Name)
		}
	}
	if strings.Contains(guidance, "draw an inline SVG mark — do not link") {
		t.Error("assets guidance still says to draw a mark instead of using a real logo")
	}
	icons := designGuidance("icons", "", "", "")
	if !strings.Contains(icons, "never use an emoji as an interface icon") || !strings.Contains(icons, "aspect='assets'") {
		t.Error("icons guidance should keep icons to one set and send logos to aspect='assets'")
	}
}

// Each logo the guidance names answers with an SVG, and a wrong name doesn't
// (so check_page reports it). It needs the network: SPINUI_LIVE_URLS=1.
func TestBrandLogosLoad(t *testing.T) {
	if os.Getenv("SPINUI_LIVE_URLS") != "1" {
		t.Skip("set SPINUI_LIVE_URLS=1 to check the logo URLs against api.iconify.design")
	}
	client := &http.Client{Timeout: 15 * time.Second}
	status := func(name string) (int, string) {
		res, err := client.Head("https://api.iconify.design/logos/" + name + ".svg")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		res.Body.Close()
		return res.StatusCode, res.Header.Get("Content-Type")
	}
	for _, b := range brandLogos {
		if code, ct := status(b.Name); code != http.StatusOK || !strings.HasPrefix(ct, "image/svg+xml") {
			t.Errorf("%s (%s): %d %s", b.Brand, b.Name, code, ct)
		}
	}
	if code, _ := status("not-a-brand-spinui"); code != http.StatusNotFound {
		t.Errorf("an unknown logo answered %d, not 404", code)
	}
}
