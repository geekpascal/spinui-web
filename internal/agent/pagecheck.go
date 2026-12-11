package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"spinui/internal/browser"
	"spinui/internal/llm"
	"spinui/internal/tools"
)

// autoCheckEnabled reports whether SpinUI opens the pages a run changed in a
// browser before the agent finishes. On by default; SPINUI_AUTO_CHECK=0 turns
// it off.
func autoCheckEnabled() bool {
	return strings.TrimSpace(os.Getenv("SPINUI_AUTO_CHECK")) != "0"
}

// maxAutoCheckRounds is how many times a run's problems go back to the model.
// After that, what is still wrong is told to the user with the answer.
const maxAutoCheckRounds = 2

// pageFileExts are the files that change how a page looks or runs.
var pageFileExts = map[string]bool{
	".html": true, ".htm": true, ".css": true, ".scss": true, ".sass": true, ".less": true,
	".js": true, ".mjs": true, ".jsx": true, ".ts": true, ".tsx": true,
	".vue": true, ".svelte": true, ".astro": true,
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".svg": true, ".webp": true, ".avif": true, ".ico": true,
}

// pageWatch follows the pages a run changes, so SpinUI can check them in a
// browser before the agent says it's done.
type pageWatch struct {
	order      []string            // projects with changes not yet checked
	pages      map[string][]string // project → HTML pages changed
	assets     map[string][]string // project → styles and scripts changed this run, kept across checks
	lastChange map[string]time.Time
	rounds     int      // times problems went back to the model
	open       []string // problems the last check left, for the answer
	checkErr   string   // why the last check couldn't run, if it couldn't
	// recheck holds, per project, the pages the last check found problems
	// on. The next check opens them again, whatever else changed, so a fix
	// made in a style or script is confirmed on the page it was for.
	recheck map[string][]string
}

// noteChange records a file the agent wrote or deleted.
func (w *pageWatch) noteChange(reg *tools.Registry, path string) {
	ext := strings.ToLower(filepath.Ext(path))
	if reg == nil || !pageFileExts[ext] || strings.Contains(filepath.ToSlash(path), "node_modules/") {
		return
	}
	project := reg.ProjectForPath(path)
	if project == "" || strings.HasPrefix(project, ".") {
		return
	}
	// A copy of a website (clone_site) is judged against the original, which
	// clone_site compares it with, not against SpinUI's own rules: fixing its
	// colours or sizes to pass them would make it less like the original.
	if reg.ClonedFrom(path) != "" {
		return
	}
	if w.pages == nil {
		w.pages = map[string][]string{}
	}
	if w.assets == nil {
		w.assets = map[string][]string{}
		w.lastChange = map[string]time.Time{}
	}
	if !slices.Contains(w.order, project) {
		w.order = append(w.order, project)
	}
	switch ext {
	case ".html", ".htm":
		if !slices.Contains(w.pages[project], path) {
			w.pages[project] = append(w.pages[project], path)
		}
	case ".css", ".js", ".mjs":
		if !slices.Contains(w.assets[project], path) {
			w.assets[project] = append(w.assets[project], path)
		}
	}
	w.lastChange[project] = time.Now()
}

// noteOwnCheck clears a project the agent checked itself and found clean.
// Only a check of the page as it opens counts: one in dark mode, or after
// steps such as opening a menu, saw another state of it. And it doesn't
// stand in for confirming the problems an earlier check sent back: the
// next check does that, so the answer doesn't call them still open.
func (w *pageWatch) noteOwnCheck(reg *tools.Registry, args string, result tools.Result) {
	if reg == nil || result.Error != "" || !strings.Contains(result.Output, "No problems found") {
		return
	}
	var a struct {
		Path    string          `json:"path"`
		Dark    any             `json:"dark"`
		Actions json.RawMessage `json:"actions"`
	}
	_ = json.Unmarshal([]byte(args), &a)
	if strings.EqualFold(fmt.Sprint(a.Dark), "true") {
		return
	}
	if steps := strings.TrimSpace(string(a.Actions)); steps != "" && steps != "null" && steps != "[]" && steps != `""` {
		return
	}
	project := reg.ProjectForPath(a.Path)
	if len(w.recheck[project]) > 0 {
		return
	}
	if i := slices.Index(w.order, project); i >= 0 {
		w.order = slices.Delete(w.order, i, i+1)
		delete(w.pages, project)
	}
}

// clearChanges forgets the pages to check. The styles and scripts stay: one
// no page loads is still wrong after a later round changes something else.
func (w *pageWatch) clearChanges() {
	w.order, w.pages = nil, nil
}

// note is what the answer says about the last check: the problems it left
// open, or that it couldn't run. It is "" when the pages checked clean.
func (w *pageWatch) note() string {
	switch {
	case w.checkErr != "" && len(w.open) > 0:
		return "\n\n**Checked in a browser:** the last check couldn't run (" + w.checkErr + "). The one before it found: " + listProblems(w.open) + "."
	case w.checkErr != "":
		return "\n\n**Checked in a browser:** couldn't check the page (" + w.checkErr + ")."
	case len(w.open) == 1:
		return "\n\n**Checked in a browser:** 1 problem is still open: " + listProblems(w.open) + "."
	case len(w.open) > 1:
		return fmt.Sprintf("\n\n**Checked in a browser:** %d problems are still open: %s.", len(w.open), listProblems(w.open))
	}
	return ""
}

// autoCheckPages runs where the agent would finish. When the pages this run
// changed have problems and rounds remain, it returns a message that sends
// them back to the model, and the run goes on. Otherwise it returns a note
// for the answer naming what is still wrong (or "").
func (a *Agent) autoCheckPages(ctx context.Context, step int, emit func(Event) bool, w *pageWatch) (*llm.Message, string) {
	if !autoCheckEnabled() || a.tools == nil {
		return nil, ""
	}
	if len(w.order) == 0 {
		return nil, w.note() // nothing changed since the last check
	}
	if !tools.CheckPageAvailable() {
		w.clearChanges()
		return nil, ""
	}

	type checked struct {
		check *tools.PageCheck
		res   tools.Result
	}
	var (
		done     []checked
		findings []string
		open     []string
		stray    []string // findings about files no page loads, listed last
		strayFor []string
		failed   string
	)
	logErrors := a.tools.DevLogErrors()
	recheck := map[string][]string{}
	var refs []string // the sites whose look the projects take (take_design)
	for _, project := range w.order {
		refs = append(refs, a.tools.DesignReferences(project)...)
		var loaded []string // files the project's plain pages load
		allStatic := true
		// The pages with problems last time first: they say whether the
		// fixes worked.
		pages := append(slices.Clone(w.recheck[project]), w.pages[project]...)
		targets := a.tools.AutoCheckTargets(project, pages, w.lastChange[project])
		for _, target := range targets {
			if ctx.Err() != nil {
				return nil, ""
			}
			argBytes, _ := json.Marshal(map[string]any{"path": target.Path, "url": target.URL, "auto": true})
			args := string(argBytes)
			if !emit(Event{Type: "tool_call", Step: step, Name: "check_page", Args: args}) {
				return nil, ""
			}
			check, err := a.tools.CheckPage(ctx, target.Path, target.URL, "")
			if err != nil {
				emit(toolResultEvent(step, "check_page", args, tools.Result{Error: err.Error()}, FileChange{}))
				if failed == "" {
					failed = firstLine(err.Error())
				}
				allStatic = false
				if slices.Contains(w.recheck[project], target.Path) { // still to confirm
					recheck[project] = append(recheck[project], target.Path)
				}
				continue
			}
			res := check.Result(logErrors)
			emit(toolResultEvent(step, "check_page", args, res, FileChange{}))
			done = append(done, checked{check, res})
			allStatic = allStatic && target.Static
			for _, f := range check.Loaded {
				loaded = append(loaded, strings.TrimPrefix(f, "/"))
			}
			// A page with a dark mode is checked in it too, at desktop size:
			// its colours change, the rest is the same page.
			problems := len(check.Problems)
			if check.HasDarkMode() {
				if dark := a.darkCheck(ctx, step, emit, target, check, logErrors); dark != nil {
					done = append(done, checked{dark, dark.Result(logErrors)})
					problems += len(dark.Problems)
				}
			}
			if problems > 0 && target.Path != "" {
				recheck[project] = append(recheck[project], target.Path)
			}
		}
		// A style or script the agent changed that no page loads does
		// nothing: small models often write css/style.css's change into a
		// new style.css. Plain sites only; a bundler renames its files.
		if len(targets) > 0 && allStatic {
			if files := a.unloadedAssets(project, w.assets[project], loaded); len(files) > 0 {
				stray = append(stray, strayAssetsFinding(project, files, loaded))
				for _, f := range files {
					strayFor = append(strayFor, f+" is never loaded by a page")
				}
			}
		}
	}
	w.clearChanges()
	w.recheck = recheck

	if len(done) == 0 && failed != "" {
		w.checkErr = failed // keep what the last good check found
		return nil, w.note()
	}
	w.checkErr = ""

	var images []llm.StoredImage
	for _, c := range done {
		if len(c.check.Problems) == 0 {
			continue
		}
		findings = append(findings, c.check.Findings(logErrors))
		page := c.check.Page
		if c.check.Options.Dark {
			page += " in dark mode"
		}
		for _, p := range c.check.Problems {
			msg := p.Message
			if r := []rune(msg); len(r) > 140 {
				msg = string(r[:140]) + "…"
			}
			open = append(open, fmt.Sprintf("%s: %s", page, msg))
		}
		for _, img := range c.res.Images {
			images = append(images, llm.StoredImage{Path: img.Path, DataURL: img.DataURL, MimeType: img.MimeType})
		}
	}
	findings = append(findings, stray...)
	w.open = append(open, strayFor...)
	if len(findings) == 0 {
		return nil, ""
	}
	if w.rounds >= maxAutoCheckRounds {
		return nil, w.note()
	}
	w.rounds++

	text := "[auto-check] Before you finish: SpinUI opened the pages you changed in a real browser, at desktop and phone size, and found problems.\n\n" +
		strings.Join(findings, "\n\n") +
		"\n\nFix each problem at its cause in the code (not by hiding the element or deleting the feature). " +
		"Where a fix names a file and line, make that change there: read that part of the file, then edit it. " +
		"Keep everything else you built for the task, and don't delete files the page uses. Then finish with a short summary; the pages are checked again." +
		designNote(refs)
	msg := llm.Message{Role: "user", Content: text}
	if len(images) > 0 && llm.SupportsVision(a.llm.Config()) {
		msg = llm.BuildVisionMessage(text+"\n\nScreenshots of the pages are attached.", images)
	}
	emit(Event{Type: "continue", Step: step, Content: "Fixing what the browser check found"})
	return &msg, ""
}

// designNote, for a project that takes its look from a website, keeps the
// check's fixes from changing the site's design: its colours and type are
// what the user asked for.
func designNote(sites []string) string {
	if len(sites) == 0 {
		return ""
	}
	return fmt.Sprintf("\n\nThis project takes its look from %s (the kit in .spinui/reference/). Fix what's broken, but where a problem is that "+
		"site's own colours or type (a contrast ratio, a text size), keep them: tell the user, with the change that would pass, and let them decide.",
		strings.Join(sites, " and "))
}

// darkCheck checks a page again in dark mode, at desktop size, and keeps
// only what the check in light mode didn't find. It returns nil when the
// check couldn't run.
func (a *Agent) darkCheck(ctx context.Context, step int, emit func(Event) bool, target tools.CheckTarget, light *tools.PageCheck, logErrors []string) *tools.PageCheck {
	if ctx.Err() != nil {
		return nil
	}
	argBytes, _ := json.Marshal(map[string]any{"path": target.Path, "url": target.URL, "size": "desktop", "dark": true, "auto": true})
	args := string(argBytes)
	if !emit(Event{Type: "tool_call", Step: step, Name: "check_page", Args: args}) {
		return nil
	}
	check, err := a.tools.CheckPageWith(ctx, target.Path, target.URL, "desktop", browser.Options{Dark: true})
	if err != nil {
		emit(toolResultEvent(step, "check_page", args, tools.Result{Error: err.Error()}, FileChange{}))
		return nil
	}
	seen := map[string]bool{}
	for _, p := range light.Problems {
		seen[p.Kind+"|"+p.Message] = true
	}
	var kept []browser.Problem
	for _, p := range check.Problems {
		if seen[p.Kind+"|"+p.Message] {
			check.Left++
		} else {
			kept = append(kept, p)
		}
	}
	check.Problems = kept
	emit(toolResultEvent(step, "check_page", args, check.Result(logErrors), FileChange{}))
	return check
}

// unloadedAssets are the changed styles and scripts that still exist but
// that neither the checked pages loaded nor any page in the project links.
func (a *Agent) unloadedAssets(project string, changed, loaded []string) []string {
	abs, err := a.tools.ProjectAbsPath(project)
	if err != nil {
		return nil
	}
	var out []string
	for _, p := range changed {
		rel := strings.TrimPrefix(filepath.ToSlash(p), project+"/")
		if _, err := os.Stat(filepath.Join(abs, filepath.FromSlash(rel))); err != nil {
			continue // deleted
		}
		if slices.Contains(loaded, rel) || a.tools.LinkedFromPages(project, p) {
			continue
		}
		out = append(out, rel)
	}
	return out
}

// strayAssetsFinding tells the model what to do with styles and scripts no
// page loads, naming each file: small models follow "delete the unused file"
// by deleting the one the page does load.
func strayAssetsFinding(project string, stray, loaded []string) string {
	var b strings.Builder
	b.WriteString("[not loaded] ")
	for i, f := range stray {
		if i > 0 {
			b.WriteString(" ")
		}
		target := ""
		for _, l := range loaded {
			if path.Base(l) == path.Base(f) && l != f {
				target = l
				break
			}
		}
		switch {
		case target != "":
			fmt.Fprintf(&b, "You changed %s, but the page loads %s instead, so the change does nothing. "+
				"Add what you wrote in %s to %s with append_file or edit_file (keep everything already in %s), then delete_file %s/%s.",
				f, target, f, target, target, project, f)
		case strings.HasSuffix(f, ".css"):
			fmt.Fprintf(&b, "You changed %s, but no page loads it, so the change does nothing. "+
				"Link it in the page's <head> with <link rel=\"stylesheet\" href=\"%s\">, or move its rules into a stylesheet the page loads.", f, f)
		default:
			fmt.Fprintf(&b, "You changed %s, but no page loads it, so the change does nothing. "+
				"Load it just before </body> with <script src=\"%s\"></script>, or move its code into a script the page loads.", f, f)
		}
	}
	return b.String()
}

// listProblems names the first few problems and counts the rest.
func listProblems(open []string) string {
	const show = 3
	if len(open) <= show {
		return strings.Join(open, "; ")
	}
	return fmt.Sprintf("%s; and %d more", strings.Join(open[:show], "; "), len(open)-show)
}
