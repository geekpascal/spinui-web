package tui

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"spinui/internal/localrun"
	"spinui/internal/plan"
	"spinui/internal/planview"
	"spinui/internal/tools"
)

// A plan is shown in the transcript as a card: its overview, design
// direction with colour swatches, diagrams drawn in text, mockups and
// snapshots named, and phases with progress bars. Under it is a link to
// the same plan as a page in the browser, where diagrams are drawn by
// Mermaid, mockups run live, and the plan can be edited and approved.

// planShare is what the plan page's server reads on its own goroutines: the
// plan waiting for the user's OK, and whether the agent is at work, so the
// page says an approved plan with steps left is building or paused.
type planShare struct {
	mu       sync.Mutex
	draft    string
	waiting  bool
	building bool
}

func (p *planShare) setBuilding(on bool) {
	p.mu.Lock()
	p.building = on
	p.mu.Unlock()
}

func (p *planShare) isBuilding() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.building
}

func (p *planShare) pending() (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.draft, p.waiting
}

func (p *planShare) set(md string) {
	p.mu.Lock()
	p.draft, p.waiting = md, true
	p.mu.Unlock()
}

func (p *planShare) clear() {
	p.mu.Lock()
	p.draft, p.waiting = "", false
	p.mu.Unlock()
}

// The plan page tells the TUI what the user did there.
type (
	planDecisionMsg struct{ d planview.Decision }
	planRevisedMsg  struct{ md string }
	planEditedMsg   struct {
		md  string
		err error
	}
)

// planPageURL starts the plan page the first time a plan needs it, and is
// its address ("" if it can't start).
func (m *model) planPageURL() string {
	if m.planSrv == nil && !m.planSrvFailed {
		srv, err := planview.Start(planview.Host{
			Dir:     m.planDir,
			Pending: m.plans.pending,
			Revise: func(md string) {
				m.plans.set(md)
				m.send(planRevisedMsg{md})
			},
			Decide:   func(d planview.Decision) { m.send(planDecisionMsg{d}) },
			Save:     tools.WritePlan,
			Building: m.plans.isBuilding,
		})
		if err != nil {
			m.planSrvFailed = true
			return ""
		}
		m.planSrv = srv
	}
	if m.planSrv == nil {
		return ""
	}
	return m.planSrv.URL()
}

// planDir is the folder whose .spinui/ holds the plan: the project the agent
// works in, which manage_plan writes to, else the folder SpinUI opened.
func (m *model) planDir() string {
	reg := m.sess.Registry
	if name := reg.ActiveProjectName(); name != "" {
		if dir, err := reg.ProjectAbsPath(name); err == nil && dir != "" {
			return dir
		}
	}
	return m.sess.Dir
}

func (m *model) send(msg tea.Msg) {
	if m.out != nil {
		m.out.Send(msg)
	}
}

func (m *model) notifyPlanPage() {
	if m.planSrv != nil {
		m.planSrv.Notify()
	}
}

func (m *model) closePlanPage() {
	if m.planSrv != nil {
		m.planSrv.Close()
		m.planSrv = nil
	}
}

// showPlan replaces the plan waiting for an OK, on its card and its page.
func (m *model) showPlan(md string) {
	req := m.pending
	if req == nil || req.kind != approvePlan {
		return
	}
	req.plan = md
	if req.block != nil {
		req.block.text = md
		req.block.invalidate()
	}
	m.plans.set(md)
	m.notifyPlanPage()
}

// handlePlanMsg acts on what the user did on the plan page or in their
// editor. It's false for any other message.
func (m *model) handlePlanMsg(msg tea.Msg) bool {
	switch msg := msg.(type) {
	case planRevisedMsg:
		if m.pending != nil && m.pending.kind == approvePlan && msg.md != m.pending.plan {
			m.showPlan(msg.md)
			m.push(&block{kind: kindNotice, text: "You changed the plan in the browser; the card above shows it."})
		}
	case planDecisionMsg:
		if m.pending == nil || m.pending.kind != approvePlan {
			break
		}
		if msg.d.Approve {
			m.showPlan(msg.d.Plan)
			m.push(&block{kind: kindNotice, tone: "ok", text: "You approved the plan in the browser."})
			m.resolve(true, localrun.RebuildPlanArgs(msg.d.Plan))
			break
		}
		md := msg.d.Plan
		if msg.d.Notes != "" {
			md += "\n\n## User-requested changes\n" + msg.d.Notes
			m.push(&block{kind: kindUser, text: msg.d.Notes})
		}
		m.resolve(false, localrun.RebuildPlanArgs(md))
	case planEditedMsg:
		m.takeBack()
		switch {
		case msg.err != nil:
			m.push(&block{kind: kindError, text: "Couldn't edit the plan: " + msg.err.Error()})
		case m.pending == nil || m.pending.kind != approvePlan:
		case strings.TrimSpace(msg.md) == "" || strings.TrimSpace(msg.md) == strings.TrimSpace(m.pending.plan):
			m.push(&block{kind: kindNotice, text: "The plan is unchanged."})
		default:
			m.showPlan(strings.TrimSpace(msg.md))
			m.push(&block{kind: kindNotice, tone: "ok", text: "Plan updated from your editor. y builds it."})
		}
	default:
		return false
	}
	m.refresh()
	return true
}

// editorCommand is the user's editor: $VISUAL, $EDITOR, else one every
// system has.
func editorCommand() []string {
	for _, v := range []string{"VISUAL", "EDITOR"} {
		if f := strings.Fields(os.Getenv(v)); len(f) > 0 {
			return f
		}
	}
	if runtime.GOOS == "windows" {
		return []string{"notepad"}
	}
	return []string{"vi"}
}

// editPlan opens the waiting plan in the user's editor, the TUI paused
// until it closes.
func editPlan(md string) tea.Cmd {
	f, err := os.CreateTemp("", "spinui-plan-*.md")
	if err != nil {
		return func() tea.Msg { return planEditedMsg{err: err} }
	}
	name := f.Name()
	_, err = f.WriteString(md + "\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(name)
		return func() tea.Msg { return planEditedMsg{err: err} }
	}
	ed := editorCommand()
	cmd := exec.Command(ed[0], append(ed[1:], name)...)
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		defer os.Remove(name)
		if err != nil {
			return planEditedMsg{err: fmt.Errorf("%s: %w", ed[0], err)}
		}
		data, err := os.ReadFile(name)
		return planEditedMsg{md: string(data), err: err}
	})
}

// ── Drawing the card ────────────────────────────────────────────────────────

// diagramStyle colours a diagram's cells.
func diagramStyle(c plan.Class, s string) string {
	switch c {
	case plan.Border:
		return sAccent.Render(s)
	case plan.Name:
		return sText.Render(s)
	case plan.Line:
		return sMuted.Render(s)
	case plan.Head:
		return sBrand.Render(s)
	case plan.Note:
		return sItalic.Render(s)
	}
	return s
}

func sectionTitle(s string) string {
	return sBrand.Render(strings.ToUpper(s))
}

// swatchRow lays out colour chips with their names, wrapped to width.
func swatchRow(sw []plan.Swatch, width int) string {
	var lines []string
	line, lineW := "", 0
	for _, s := range sw {
		name := s.Name
		if name == "" {
			name = s.Hex
		}
		chip := lipgloss.NewStyle().Background(lipgloss.Color(s.Hex)).Render("    ")
		item := chip + " " + sText.Render(name) + " " + sFaint.Render(strings.ToUpper(s.Hex))
		w := lipgloss.Width(item)
		if lineW > 0 && lineW+3+w > width {
			lines = append(lines, line)
			line, lineW = "", 0
		}
		if lineW > 0 {
			line += "   "
			lineW += 3
		}
		line += item
		lineW += w
	}
	if line != "" {
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// progressBar is a bar of n cells, done of total filled.
func progressBar(done, total, n int) string {
	if total <= 0 {
		return ""
	}
	fill := done * n / total
	style := sAccent
	if done == total {
		style = sOK
	}
	return style.Render(strings.Repeat("━", fill)) + sDivider.Render(strings.Repeat("━", n-fill))
}

func drawPhases(phases []plan.Phase, nextLine, width int) string {
	var out []string
	for i, p := range phases {
		title := p.Title
		if title == "" {
			title = fmt.Sprintf("Phase %d", i+1)
		}
		count := fmt.Sprintf("%d/%d", p.Done(), len(p.Steps))
		mark := sFaint.Render("○")
		switch {
		case len(p.Steps) > 0 && p.Done() == len(p.Steps):
			mark = sOK.Render("●")
		case p.Done() > 0:
			mark = sAccent.Render("◐")
		}
		barW := min(16, max(6, width/5))
		head := mark + " " + sBold.Render(title)
		room := width - lipgloss.Width(head) - barW - len(count) - 3
		if room < 0 {
			head = mark + " " + sBold.Render(ansi.Truncate(title, max(width-barW-len(count)-6, 4), "…"))
			room = width - lipgloss.Width(head) - barW - len(count) - 3
		}
		out = append(out, head+strings.Repeat(" ", max(room, 1))+progressBar(p.Done(), len(p.Steps), barW)+" "+sFaint.Render(count))
		for _, st := range p.Steps {
			box, style := sFaint.Render("☐"), sText
			if st.Done {
				box, style = sOK.Render("☑"), sMuted
			}
			if st.Line == nextLine {
				box, style = sAccent.Render("▸"), sBold
			}
			for j, l := range strings.Split(ansi.Wordwrap(st.Text, max(width-4, 10), " "), "\n") {
				lead := "    "
				if j == 0 {
					lead = "  " + box + " "
				}
				out = append(out, lead+style.Render(l))
			}
		}
		if i < len(phases)-1 {
			out = append(out, "")
		}
	}
	return strings.Join(out, "\n")
}

// drawPlan draws a plan as the card the transcript shows.
func (r *renderer) drawPlan(md string, width int, waiting bool) string {
	d := plan.Parse(md)
	inner := max(width-6, 20)
	var parts []string

	label := "PLAN"
	if waiting {
		label = "PROPOSED PLAN"
	}
	head := sFaint.Render(label)
	if d.Title != "" {
		head += "\n" + sBold.Render(wrap(d.Title, inner))
	}
	parts = append(parts, head)

	c := d.Count()
	var facts []string
	add := func(n int, one, many string) {
		if n == 1 {
			facts = append(facts, "1 "+one)
		} else if n > 1 {
			facts = append(facts, fmt.Sprintf("%d %s", n, many))
		}
	}
	if c.Phases > 1 {
		add(c.Phases, "phase", "phases")
	}
	add(c.Steps, "step", "steps")
	add(c.Diagrams, "diagram", "diagrams")
	add(c.Mockups, "mockup", "mockups")
	add(c.Snapshots, "snapshot", "snapshots")
	if c.Done > 0 {
		facts = append(facts, fmt.Sprintf("%d done", c.Done))
	}

	nextLine := -1
	for _, p := range d.Phases {
		for _, s := range p.Steps {
			if !s.Done && nextLine < 0 {
				nextLine = s.Line
			}
		}
	}

	paletteShown := false
	for _, sec := range d.Sections {
		var body []string
		if sec.Kind == "design" && !paletteShown && (len(d.Palette) > 0 || len(d.Fonts) > 0) {
			paletteShown = true
			if len(d.Palette) > 0 {
				body = append(body, swatchRow(d.Palette, inner))
			}
			if len(d.Fonts) > 0 {
				body = append(body, sFaint.Render("Type  ")+sText.Render(strings.Join(d.Fonts, " · ")))
			}
		}
		for _, b := range sec.Blocks {
			switch b.Kind {
			case plan.Text:
				text := b.Text
				if sec.Kind == "design" && paletteShown {
					text = plan.DesignProse(text) // the swatches show the rest
				}
				if strings.TrimSpace(text) != "" {
					body = append(body, r.markdown(text, inner))
				}
			case plan.Code:
				body = append(body, r.markdown("```"+b.Lang+"\n"+b.Text+"\n```", inner))
			case plan.Diagram:
				if pic, ok := plan.Render(b.Text, inner); ok {
					body = append(body, strings.Join(pic.Lines(diagramStyle), "\n"))
				} else {
					kind := b.Lang
					if kind == "" {
						kind = "Mermaid"
					}
					body = append(body, sAccent.Render("◇ ")+sText.Render(kind+" diagram")+sFaint.Render(" · drawn on the plan's page"))
				}
			case plan.Mockup:
				body = append(body, sAccent.Render("▣ ")+sText.Render(b.Title)+sFaint.Render(" · a live HTML mockup, on the plan's page"))
			case plan.Snapshot:
				title := b.Title
				if title == "" {
					title = b.Path
				}
				body = append(body, sAccent.Render("◫ ")+sText.Render(title)+sFaint.Render(" · "+b.Path))
			case plan.Steps:
				body = append(body, drawPhases(b.Phases, nextLine, inner))
			}
		}
		if len(body) == 0 {
			continue
		}
		text := strings.Join(body, "\n\n")
		if sec.Title != "" {
			text = sectionTitle(sec.Title) + "\n" + text
		}
		parts = append(parts, text)
	}
	if len(facts) > 0 {
		parts = append(parts, sFaint.Render(strings.Join(facts, " · ")))
	}
	return sPlanBox.Width(width - 2).Render(strings.Join(parts, "\n\n"))
}

// planLink is the line under a plan's card that opens it in the browser.
func planLink(url string, width int) string {
	if url == "" {
		return ""
	}
	line := sAccent.Render("↗") + " " + sBold.Render("Open the plan") + "  " + sLink.Render(url)
	if lipgloss.Width(line) > width {
		return sAccent.Render("↗") + " " + sLink.Render(url) // the address whole, so a click still opens it
	}
	if lipgloss.Width(line)+28 <= width {
		line += sFaint.Render("  diagrams, mockups, edits")
	}
	return line
}
