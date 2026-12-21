package tools

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"
	"time"

	"spinui/internal/browser"
)

// sitePages is how many pages check_page opens with pages "all".
const sitePages = 8

// siteImages is how many pages' screenshots, besides the first page's, the
// model is shown after a site check. Pages with problems come first.
const siteImages = 3

// SiteCheck is check_page with pages "all": the page it started from, then
// the pages of the same site it reached by following links.
type SiteCheck struct {
	Pages     []*PageCheck // in the order opened; the first is where it started
	NotOpened []string     // pages it found links to but didn't open
	Skipped   []string     // links that look like actions (log out, delete…), not followed
	Dark      bool         // checked in dark mode
}

// CheckSite checks a project page (or a local URL) and the pages of the
// same site it links to.
func (r *Registry) CheckSite(ctx context.Context, pagePath, pageURL, size string, dark bool) (*SiteCheck, error) {
	views, err := checkViews(size)
	if err != nil {
		return nil, err
	}
	target, label, stop, err := r.pageTarget(pagePath, pageURL)
	if err != nil {
		return nil, err
	}
	defer stop()

	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	opts := browser.Options{Dark: dark}
	if pageURL == "" && r.ClonedFrom(pagePath) != "" {
		opts.Dial = copyDial(target)
	}
	site, err := browser.CheckSite(ctx, target, views, sitePages, opts)
	if err != nil {
		return nil, fmt.Errorf("couldn't check %s: %w", label, err)
	}
	name := siteLabels(target, label)
	out := &SiteCheck{Dark: dark}
	stamp := time.Now().UnixNano()
	for i, rep := range site.Pages {
		page := name(rep.URL)
		out.Pages = append(out.Pages, &PageCheck{
			Page:     page,
			Problems: rep.Problems,
			Views:    rep.Views,
			Shots:    r.saveShotsAs(rep.Views, fmt.Sprintf("%d-p%02d", stamp, i), page),
			Loaded:   rep.Loaded,
		})
	}
	for _, u := range site.NotOpened {
		out.NotOpened = append(out.NotOpened, name(u))
	}
	for _, u := range site.Skipped {
		out.Skipped = append(out.Skipped, name(u))
	}
	return out, nil
}

// siteLabels names the pages of a site check: their path in the project
// when SpinUI serves the files ("about.html", "dist/pricing.html"), and
// their path on the server otherwise ("/pricing").
func siteLabels(target, label string) func(string) string {
	t, err := url.Parse(target)
	served := err == nil && label != target
	prefix := ""
	if served {
		prefix = strings.TrimSuffix(label, strings.TrimPrefix(t.Path, "/"))
	}
	return func(raw string) string {
		if served && raw == target {
			return label
		}
		u, err := url.Parse(raw)
		if err != nil {
			return raw
		}
		if served {
			p := strings.TrimPrefix(u.Path, "/")
			if p == "" || strings.HasSuffix(p, "/") {
				p += "index.html"
			}
			return prefix + p
		}
		s := u.Path
		if s == "" {
			s = "/"
		}
		if u.RawQuery != "" {
			s += "?" + u.RawQuery
		}
		return s
	}
}

// problemCount is how many problems the check found on all its pages.
func (s *SiteCheck) problemCount() int {
	n := 0
	for _, p := range s.Pages {
		n += len(p.Problems)
	}
	return n
}

// Report is the text the model reads.
func (s *SiteCheck) Report(logErrors []string) string {
	b := s.Findings(logErrors)
	if s.problemCount() > 0 {
		return b + "\n\nFix each problem at its cause (not by hiding the element): where a fix names a file and line, change that rule. Then check again: the pages you changed, or the whole site with pages \"all\"."
	}
	return b + "\n\nIf you can see the screenshots, also make sure each page's layout and look match what the user asked for."
}

// Findings is what was opened and what was found, page by page, without
// advice.
func (s *SiteCheck) Findings(logErrors []string) string {
	var b strings.Builder
	first := s.Pages[0]
	var sizes []string
	for _, v := range first.Views {
		sizes = append(sizes, fmt.Sprintf("%s (%d×%d)", v.Viewport.Name, v.Viewport.Width, v.Viewport.Height))
	}
	n := len(s.Pages)
	fmt.Fprintf(&b, "Opened %d page%s of the site in a browser at %s.\n", n, plural(n), strings.Join(sizes, " and "))
	writeOptions(&b, browser.Options{Dark: s.Dark}, nil)
	var others []string
	for _, p := range s.Pages[1:] {
		others = append(others, p.Page)
	}
	if len(others) > 0 {
		fmt.Fprintf(&b, "Started at %s and followed its links to %s.\n", first.Page, strings.Join(others, ", "))
	} else {
		fmt.Fprintf(&b, "Started at %s, which links to no other page of the site.\n", first.Page)
	}
	if len(s.NotOpened) > 0 {
		fmt.Fprintf(&b, "Not opened (%d pages at most): %s\n", sitePages, listSome(s.NotOpened, 12))
	}
	if len(s.Skipped) > 0 {
		fmt.Fprintf(&b, "Not followed, because they look like actions: %s\n", listSome(s.Skipped, 8))
	}
	b.WriteString("\nWhat's on each page:\n")
	for _, p := range s.Pages {
		outline := "(nothing could be read)"
		if len(p.Views) > 0 && p.Views[0].Outline != "" {
			outline = p.Views[0].Outline
		}
		fmt.Fprintf(&b, "- %s: %s\n", p.Page, outline)
		if note := dialogNote(p.Views); note != "" {
			fmt.Fprintf(&b, "  %s\n", note)
		}
	}

	total := s.problemCount()
	if total == 0 {
		fmt.Fprintf(&b, "\nNo problems found on any of the %d page%s: no script errors, failed files or links that lead nowhere, every image and icon shows, nothing scrolls sideways on a phone, and the text is readable.\n", n, plural(n))
	} else {
		fmt.Fprintf(&b, "\n%d problem%s:\n", total, plural(total))
		num := 0
		var clean []string
		for _, p := range s.Pages {
			if len(p.Problems) == 0 {
				clean = append(clean, p.Page)
				continue
			}
			fmt.Fprintf(&b, "\n%s — %d problem%s:\n", p.Page, len(p.Problems), plural(len(p.Problems)))
			for _, pr := range p.Problems {
				num++
				writeProblem(&b, num, pr, len(p.Views))
			}
		}
		if len(clean) > 0 {
			fmt.Fprintf(&b, "\nNothing wrong on %s.\n", strings.Join(clean, ", "))
		}
	}
	writeLogErrors(&b, logErrors)
	return strings.TrimRight(b.String(), "\n")
}

// Result is the tool result: the report, every page's screenshots and
// problems for the UI, and for the model the first page's screenshots plus
// a few more pages' desktop ones, pages with problems first.
func (s *SiteCheck) Result(logErrors []string) Result {
	res := Result{Output: s.Report(logErrors)}
	for _, p := range s.Pages {
		res.Shots = append(res.Shots, p.Shots...)
		for _, pr := range p.Problems {
			up := uiProblem(pr)
			up.Page = p.Page
			res.Problems = append(res.Problems, up)
		}
	}
	image := func(p *PageCheck, v browser.View) {
		if len(v.Screenshot) > 0 {
			res.Images = append(res.Images, Image{
				Path:     fmt.Sprintf("%s at %s size", p.Page, v.Viewport.Name),
				MimeType: "image/jpeg",
				DataURL:  "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(v.Screenshot),
			})
		}
	}
	for _, v := range s.Pages[0].Views {
		image(s.Pages[0], v)
	}
	more := 0
	for _, withProblems := range []bool{true, false} {
		for _, p := range s.Pages[1:] {
			if more >= siteImages || (len(p.Problems) > 0) != withProblems || len(p.Views) == 0 {
				continue
			}
			image(p, p.Views[0])
			more++
		}
	}
	return res
}

// listSome joins up to n items and counts the rest.
func listSome(items []string, n int) string {
	if len(items) <= n {
		return strings.Join(items, ", ")
	}
	return strings.Join(items[:n], ", ") + fmt.Sprintf(" and %d more", len(items)-n)
}
