package plan

import (
	"strings"
	"testing"

	"github.com/mattn/go-runewidth"
)

const samplePlan = "# Pulse — a landing page for a running app\n\n" +
	"## Overview\nA fast, calm landing page that gets runners to sign up.\n\n" +
	"## Design direction\n" +
	"- Mood: calm, editorial, lots of air\n" +
	"- Palette: Ink #0F172A · Paper #F8FAFC · Accent #6366F1 (buttons and links)\n" +
	"- **Type**: `Inter` for UI, `Fraunces` for headings\n\n" +
	"![Stripe's pricing page](plan/stripe-pricing.jpg)\n\n" +
	"## User flow\n```mermaid\nflowchart TD\n  A[Landing] --> B{Signed in?}\n  B -- yes --> C[Dashboard]\n  B -- no --> D[Sign up]\n```\n\n" +
	"## Mockups\n```html title=\"Hero\"\n<section class=hero><h1>Run further</h1></section>\n```\n\n" +
	"## Steps\n### Phase 1 — Foundation\n- [x] Tokens and type scale\n- [ ] Layout grid\n  with a note under it\n" +
	"### Phase 2 — Pages\n- [ ] Hero\n- [ ] Pricing\n\n" +
	"## Risks\n- The hero video may be heavy on phones\n\n" +
	"## Done when\n- Lighthouse performance is 90 or more on a phone\n"

func TestParseReadsEveryPart(t *testing.T) {
	d := Parse(samplePlan)
	if d.Title != "Pulse — a landing page for a running app" {
		t.Errorf("title = %q", d.Title)
	}
	var kinds []string
	for _, s := range d.Sections {
		kinds = append(kinds, s.Title+"="+s.Kind)
	}
	if got := strings.Join(kinds, ", "); got != "Overview=overview, Design direction=design, User flow=other, Mockups=other, Steps=steps, Risks=risks, Done when=checks" {
		t.Errorf("sections = %s", got)
	}

	if len(d.Phases) != 2 || d.Phases[0].Title != "Phase 1 — Foundation" || d.Phases[1].Title != "Phase 2 — Pages" {
		t.Fatalf("phases = %+v", d.Phases)
	}
	if p := d.Phases[0]; len(p.Steps) != 2 || p.Done() != 1 || !p.Steps[0].Done || p.Steps[1].Text != "Layout grid" {
		t.Errorf("phase 1 = %+v", p)
	}
	if l := d.Phases[1].Steps[1].Line; d.Lines[l] != "- [ ] Pricing" {
		t.Errorf("the Pricing step points at line %d: %q", l, d.Lines[l])
	}

	want := []Swatch{{"#0f172a", "Ink"}, {"#f8fafc", "Paper"}, {"#6366f1", "Accent"}}
	if len(d.Palette) != 3 {
		t.Fatalf("palette = %+v", d.Palette)
	}
	for i, w := range want {
		if d.Palette[i] != w {
			t.Errorf("swatch %d = %+v, want %+v", i, d.Palette[i], w)
		}
	}
	if strings.Join(d.Fonts, ",") != "Inter,Fraunces" {
		t.Errorf("fonts = %q", d.Fonts)
	}

	c := d.Count()
	if c != (Counts{Steps: 4, Done: 1, Phases: 2, Diagrams: 1, Mockups: 1, Snapshots: 1}) {
		t.Errorf("counts = %+v", c)
	}
	var diagram, mockup, snap Block
	for _, s := range d.Sections {
		for _, b := range s.Blocks {
			switch b.Kind {
			case Diagram:
				diagram = b
			case Mockup:
				mockup = b
			case Snapshot:
				snap = b
			}
		}
	}
	if diagram.Lang != "flowchart" || !strings.HasPrefix(diagram.Text, "flowchart TD") || d.Lines[diagram.Start] != "```mermaid" || d.Lines[diagram.End-1] != "```" {
		t.Errorf("diagram = %+v", diagram)
	}
	if mockup.Title != "Hero" || !strings.Contains(mockup.Text, "Run further") {
		t.Errorf("mockup = %+v", mockup)
	}
	if snap.Title != "Stripe's pricing page" || snap.Path != "plan/stripe-pricing.jpg" {
		t.Errorf("snapshot = %+v", snap)
	}
}

func TestPlanWithoutHeadingsStillHasItsSteps(t *testing.T) {
	d := Parse("Fix the header\n- [ ] Read header.css\n- [x] Make the logo smaller")
	if d.Title != "" || len(d.Phases) != 1 || len(d.Phases[0].Steps) != 2 || d.Phases[0].Done() != 1 {
		t.Fatalf("got %+v", d)
	}
}

func TestSetStepTicksOnlyThatStep(t *testing.T) {
	d := Parse(samplePlan)
	line := d.Phases[1].Steps[0].Line
	md, ok := SetStep(samplePlan, line, true)
	if !ok {
		t.Fatal("SetStep failed")
	}
	after := Parse(md)
	if !after.Phases[1].Steps[0].Done || after.Count().Done != 2 {
		t.Errorf("after ticking: %+v", after.Phases)
	}
	if strings.Count(md, "\n") != strings.Count(samplePlan, "\n") {
		t.Error("ticking changed the line count")
	}
	if _, ok := SetStep(samplePlan, 0, true); ok {
		t.Error("ticked a line that isn't a step")
	}
}

func TestSwatchNamesAndFonts(t *testing.T) {
	cases := map[string][]Swatch{
		"- **Primary**: #FF5A1F":                   {{"#ff5a1f", "Primary"}},
		"#111 text, #fff background":               {{"#111111", "text"}, {"#ffffff", "background"}},
		"Accent `#6366F1` for links":               {{"#6366f1", "Accent"}},
		"| Surface | #1E293B |":                    {{"#1e293b", "Surface"}},
		"Issue #12 isn't a colour, nor is #abcdeg": nil,
	}
	for line, want := range cases {
		got := SwatchesIn(line)
		if len(got) != len(want) {
			t.Errorf("SwatchesIn(%q) = %+v, want %+v", line, got, want)
			continue
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("SwatchesIn(%q)[%d] = %+v, want %+v", line, i, got[i], want[i])
			}
		}
	}
	fonts := map[string]string{
		"- Fonts: Inter + Fraunces":                         "Inter,Fraunces",
		"Typography: \"Space Grotesk\" for headings":        "Space Grotesk",
		"**Type:** General Sans (headings), Inter for body": "General Sans,Inter",
		"Type of page: landing":                             "",
	}
	for line, want := range fonts {
		if got := strings.Join(FontsIn(line), ","); got != want {
			t.Errorf("FontsIn(%q) = %q, want %q", line, got, want)
		}
	}
}

func TestParseGraphReadsMermaid(t *testing.T) {
	g, ok := ParseGraph(`flowchart LR
  %% a comment
  classDef hot fill:#f00
  A([Start]):::hot --> B & C
  B -->|"yes, go"| D{{Check}}
  C -- box --> D
  D -.-> E((End)); E ==> F[/"Ship it"/]
  click A "https://example.com"`)
	if !ok || g.Dir != "LR" {
		t.Fatalf("ok=%v dir=%s", ok, g.Dir)
	}
	var nodes []string
	for _, n := range g.Nodes {
		nodes = append(nodes, n.ID+":"+n.Label+":"+n.Shape)
	}
	if got := strings.Join(nodes, " "); got != "A:Start:round B:B:rect C:C:rect D:Check:decision E:End:circle F:Ship it:rect" {
		t.Errorf("nodes = %s", got)
	}
	var edges []string
	for _, e := range g.Edges {
		edges = append(edges, e.From+">"+e.To+"("+e.Label+","+e.Style+")")
	}
	if got := strings.Join(edges, " "); got != "A>B(,solid) A>C(,solid) B>D(yes, go,solid) C>D(box,solid) D>E(,dotted) E>F(,thick)" {
		t.Errorf("edges = %s", got)
	}
	if _, ok := ParseGraph("pie\n \"a\": 1"); ok {
		t.Error("a pie chart read as a graph")
	}
}

func TestDrawFitsAndShowsEveryNode(t *testing.T) {
	g, _ := ParseGraph("flowchart TD\n  A[Landing page] --> B{Signed in?}\n  B -- yes --> C[Dashboard]\n  B -- no --> D[Sign up]\n  D --> C\n  C --> A")
	p := Draw(g, 80)
	text := p.String()
	for _, want := range []string{"Landing page", "Signed in?", "Dashboard", "Sign up", "yes", "no", "▼", "▲"} {
		if !strings.Contains(text, want) {
			t.Errorf("the drawing lacks %q:\n%s", want, text)
		}
	}
	for i, line := range strings.Split(text, "\n") {
		if w := runewidth.StringWidth(line); w > 80 {
			t.Errorf("line %d is %d wide", i, w)
		}
	}
	// Each node once.
	if n := strings.Count(text, "Dashboard"); n != 1 {
		t.Errorf("Dashboard drawn %d times", n)
	}

	// Too narrow for boxes: an outline instead.
	narrow := Draw(g, 16).String()
	if !strings.Contains(narrow, "─▶") || strings.Contains(narrow, "┌") {
		t.Errorf("a narrow drawing should be an outline:\n%s", narrow)
	}
	for _, line := range strings.Split(narrow, "\n") {
		if runewidth.StringWidth(line) > 16 {
			t.Errorf("outline line too wide: %q", line)
		}
	}
}

func TestDrawStyles(t *testing.T) {
	g, _ := ParseGraph("flowchart TD\n  A[One] --> B[Two]")
	lines := Draw(g, 80).Lines(func(c Class, s string) string {
		switch c {
		case Border:
			return "<b>" + s + "</b>"
		case Head:
			return "<h>" + s + "</h>"
		}
		return s
	})
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "<h>▼</h>") || !strings.Contains(joined, "<b>┌─────┐</b>") {
		t.Errorf("styled lines:\n%s", joined)
	}
}

func TestRenderOtherDiagrams(t *testing.T) {
	cases := map[string][]string{
		"sequenceDiagram\n  U->>A: open\n  A-->>U: page":              {"│ open", "►", "◄"},
		"pie title Traffic\n  \"Search\" : 3\n  \"Social\" : 1":       {"Traffic", "Search", "75%", "25%"},
		"mindmap\n  root((Pulse))\n    Pages\n      Home\n    Design": {"Pulse", "├── Pages", "│   └── Home", "└── Design"},
		"erDiagram\n  CUSTOMER ||--o{ ORDER : places":                 {"CUSTOMER 1 ── places ── 0..* ORDER"},
		"stateDiagram-v2\n  [*] --> Idle\n  Idle --> [*]":             {"●", "Idle", "◉"},
	}
	for src, wants := range cases {
		p, ok := Render(src, 60)
		if !ok {
			t.Errorf("Render(%q) failed", src)
			continue
		}
		for _, w := range wants {
			if !strings.Contains(p.String(), w) {
				t.Errorf("Render(%q) lacks %q:\n%s", src, w, p.String())
			}
		}
	}
	if _, ok := Render("classDiagram\n  Animal <|-- Duck", 60); ok {
		t.Error("a class diagram has no text drawing yet")
	}
}

func TestDesignProseLeavesWhatSwatchesShow(t *testing.T) {
	in := "Calm and bright. Ink #0F172A · Accent #6366F1\n" +
		"- Palette: Ink #0F172A · Paper #F8FAFC\n" +
		"- **Type:** Inter for UI, Fraunces for headings\n" +
		"- Mood: editorial, warm\n" +
		"#111 text, #fff background"
	want := "Calm and bright.\n- Mood: editorial, warm"
	if got := DesignProse(in); got != want {
		t.Fatalf("DesignProse = %q, want %q", got, want)
	}
}

// A plan shaped like a design doc keeps its Context and Goals as parts of
// the plan: only a summary is the overview the page opens with.
func TestOnlyASummaryIsTheOverview(t *testing.T) {
	d := Parse("# Saved searches\n\nLet people save a search.\n\n" +
		"## Context\nSearches are logged today.\n\n## Goals and non-goals\n- Save a search\n\n" +
		"## Summary\nA flag on searches.\n\n## TL;DR\nShort.\n\n## Alternatives considered\n| Option | Why not |\n| --- | --- |\n| A table | Its own sync |\n")
	var kinds []string
	for _, s := range d.Sections {
		kinds = append(kinds, s.Title+"="+s.Kind)
	}
	want := "=overview, Context=other, Goals and non-goals=other, Summary=overview, TL;DR=overview, Alternatives considered=other"
	if got := strings.Join(kinds, ", "); got != want {
		t.Errorf("sections = %s\nwant       %s", got, want)
	}
}
