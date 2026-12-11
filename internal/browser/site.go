package browser

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

// Site is the result of checking a page and the pages of its site that it
// links to.
type Site struct {
	Pages     []*Report // in the order they were opened; the first is where it started
	NotOpened []string  // pages it found links to but didn't open: the page or time limit
	Skipped   []string  // links that look like actions (log out, delete…), never followed
}

// siteReserve is the time kept back for the page being checked when deciding
// whether another page fits before the deadline.
const siteReserve = 40 * time.Second

// maxLinkProbes caps how many links are asked for over plain HTTP, to find
// the ones that lead nowhere.
const maxLinkProbes = 60

// CheckSite checks startURL and then the pages of the same site it links
// to, nearest first, in one browser, until maxPages are checked. Every link
// is first fetched over plain HTTP: one that leads nowhere is reported on
// the page that has it, as a broken link, and isn't opened. Links that look
// like actions (log out, delete, check out…) are never followed.
//
// Of opts, only Dark applies: actions and a crop are for one page.
func CheckSite(ctx context.Context, startURL string, views []Viewport, maxPages int, opts Options) (*Site, error) {
	if len(views) == 0 {
		views = []Viewport{Desktop, Phone}
	}
	maxPages = max(maxPages, 1)
	start, err := url.Parse(startURL)
	if err != nil {
		return nil, err
	}
	b, done, err := launchFor(ctx, opts)
	if err != nil {
		return nil, err
	}
	defer done()

	type broken struct {
		page   int // the first page with a link to it
		link   Link
		status string
		pages  int // how many pages link to it
	}
	var (
		site     = &Site{}
		queue    = []string{startURL}
		seen     = map[string]bool{pageKey(start): true}
		brokenAt = map[string]*broken{}
		order    []string // broken links, in the order found
		probes   int
	)
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		if len(site.Pages) >= maxPages || (len(site.Pages) > 0 && timeLeft(ctx) < siteReserve) {
			site.NotOpened = append(site.NotOpened, next)
			continue
		}
		rep, err := checkPage(ctx, b, next, views, Options{Dark: opts.Dark})
		if err != nil {
			if len(site.Pages) == 0 {
				return nil, err
			}
			rep = &Report{URL: next, Problems: []Problem{{Kind: "load", Message: "The page couldn't be checked: " + err.Error()}}}
		}
		here := len(site.Pages)
		site.Pages = append(site.Pages, rep)

		linked := map[string]bool{}
		for _, l := range rep.Links {
			u, err := url.Parse(l.URL)
			if err != nil || u.Host != start.Host || !isPage(u) {
				continue
			}
			key := pageKey(u)
			if seen[key] {
				if bl := brokenAt[key]; bl != nil && !linked[key] && bl.page != here {
					bl.pages++
				}
				linked[key] = true
				continue
			}
			seen[key], linked[key] = true, true
			if looksLikeAction(u) {
				site.Skipped = append(site.Skipped, l.URL)
				continue
			}
			if probes >= maxLinkProbes {
				queue = append(queue, l.URL)
				continue
			}
			probes++
			final, status := fetchStatus(ctx, u)
			if final == nil {
				continue // it sends you to another site, such as a sign-in page
			}
			if status != "" {
				brokenAt[key] = &broken{page: here, link: l, status: status, pages: 1}
				order = append(order, key)
				continue
			}
			if fk := pageKey(final); fk != key {
				if seen[fk] || final.Host != start.Host {
					continue // it redirects to a page already on the list
				}
				seen[fk] = true
			}
			queue = append(queue, final.String())
		}
	}

	// A link that leads nowhere goes first on the page that has it.
	byPage := map[int][]Problem{}
	for _, key := range order {
		bl := brokenAt[key]
		also := ""
		if bl.pages > 1 {
			also = fmt.Sprintf(" (%d of the pages checked link to it)", bl.pages)
		}
		byPage[bl.page] = append(byPage[bl.page], brokenLink(bl.link, bl.status, also))
	}
	for i, ps := range byPage {
		site.Pages[i].Problems = append(ps, site.Pages[i].Problems...)
	}
	return site, nil
}

// brokenLink is the problem for a link to a page that isn't there.
func brokenLink(l Link, status, also string) Problem {
	u, _ := url.Parse(l.URL)
	target := u.RequestURI()
	text, where := l.Text, "a → "+target
	if text != "" {
		where = fmt.Sprintf("a %q", text)
	} else {
		text = target
	}
	return Problem{
		Kind:    "broken-link",
		Message: fmt.Sprintf("Link %q leads nowhere: %s %s%s. Fix: create %s, or point the link at a page that exists", text, target, status, also, target),
		Where:   where,
	}
}

// maxPageProbes caps the links MissingPages asks for.
const maxPageProbes = 20

// MissingPages asks over plain HTTP for each page of pageURL's own site
// that links goes to (a check's Report.Links) and reports the ones that
// aren't there, as CheckSite does without opening any of them. The server
// must still be up. Links that look like actions aren't asked for.
func MissingPages(ctx context.Context, pageURL string, links []Link) []Problem {
	start, err := url.Parse(pageURL)
	if err != nil {
		return nil
	}
	var out []Problem
	seen := map[string]bool{pageKey(start): true}
	probes := 0
	for _, l := range links {
		u, err := url.Parse(l.URL)
		if err != nil || u.Host != start.Host || !isPage(u) || looksLikeAction(u) || seen[pageKey(u)] {
			continue
		}
		seen[pageKey(u)] = true
		if probes++; probes > maxPageProbes || ctx.Err() != nil {
			break
		}
		if final, status := fetchStatus(ctx, u); final != nil && status != "" {
			out = append(out, brokenLink(l, status, ""))
		}
	}
	return out
}

// pageKey is a page's URL without the parts that don't change which page it
// is: the #part, and a trailing index.html.
func pageKey(u *url.URL) string {
	p := u.EscapedPath()
	for _, index := range []string{"index.html", "index.htm"} {
		if strings.HasSuffix(p, "/"+index) {
			p = strings.TrimSuffix(p, index)
		}
	}
	if p == "" {
		p = "/"
	}
	key := strings.ToLower(u.Scheme+"://"+u.Host) + p
	if u.RawQuery != "" {
		key += "?" + u.RawQuery
	}
	return key
}

// isPage reports whether a link is to a web page rather than a file such as
// a PDF, an image or a download.
func isPage(u *url.URL) bool {
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	switch strings.ToLower(path.Ext(u.Path)) {
	case "", ".html", ".htm", ".xhtml", ".shtml", ".php", ".asp", ".aspx", ".jsp":
		return true
	}
	return false
}

// actionWords are path parts that do something when opened instead of
// showing a page: logging out, deleting, paying.
var actionWords = map[string]bool{
	"logout": true, "log-out": true, "log_out": true, "signout": true, "sign-out": true, "sign_out": true, "logoff": true,
	"delete": true, "remove": true, "destroy": true, "unsubscribe": true, "cancel": true, "deactivate": true,
	"revoke": true, "disconnect": true, "reset": true, "checkout": true, "purchase": true, "pay": true, "payment": true,
}

func looksLikeAction(u *url.URL) bool {
	for _, seg := range strings.Split(strings.ToLower(u.Path), "/") {
		seg = strings.TrimSuffix(seg, path.Ext(seg))
		if actionWords[seg] || strings.HasPrefix(seg, "delete-") || strings.HasPrefix(seg, "remove-") {
			return true
		}
	}
	for _, k := range []string{"action", "do"} {
		if actionWords[strings.ToLower(u.Query().Get(k))] {
			return true
		}
	}
	return false
}

// linkClient follows redirects only within a site: a link that sends you to
// another site (a sign-in page, a payment page) isn't followed there.
var linkClient = &http.Client{
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 || req.URL.Host != via[0].URL.Host {
			return http.ErrUseLastResponse
		}
		return nil
	},
}

// fetchStatus asks for a page over plain HTTP, following redirects within
// its site. It returns where it ended up (nil when that's another site),
// and why it's broken ("returns 404 Not Found") or "" when it loads.
func fetchStatus(ctx context.Context, u *url.URL) (*url.URL, string) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return u, ""
	}
	req.Header.Set("Accept", "text/html,*/*")
	resp, err := linkClient.Do(req)
	if err != nil {
		if ctx.Err() != nil || strings.Contains(err.Error(), "certificate") {
			return u, "" // slow, or a dev server's own certificate: not broken, and the browser will tell
		}
		return u, "can't be reached (" + clip(err.Error(), 120) + ")"
	}
	defer resp.Body.Close()
	_, _ = io.CopyN(io.Discard, resp.Body, 64<<10)
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, "" // a redirect it stopped at: to another site
	}
	if resp.StatusCode >= 400 {
		return resp.Request.URL, "returns " + resp.Status
	}
	return resp.Request.URL, ""
}

func timeLeft(ctx context.Context) time.Duration {
	if d, ok := ctx.Deadline(); ok {
		return time.Until(d)
	}
	return time.Hour
}
