package tools

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"spinui/internal/browser"
	"spinui/internal/steps"
)

// cloneRecordFile, in a project's .spinui/, lists the folders that are
// copies of a website, so SpinUI judges them against the original instead
// of fixing them to its own rules.
const cloneRecordFile = "clones.json"

type cloneRecord struct {
	URL string `json:"url"`
	At  string `json:"at"`
}

func (r *Registry) cloneSiteTool() Tool {
	return Tool{
		Name: "clone_site",
		Description: "Copy a public website exactly, into a folder of the project: its pages, scripts, stylesheets, fonts, images, " +
			"icons, doodles, audio and video, and the data its scripts load, as the server sends them, so the copy looks, " +
			"moves and works like the original. It opens the site in a real browser at desktop and phone size and scrolls " +
			"through it, so files that load late or on demand are kept too, and other hosts' files (a CMS's images, a font " +
			"service) are copied with the links to them rewritten. Analytics and tracking scripts are left out. Then it serves " +
			"the copy and compares it with the original, screen by screen, and says what differs and what is missing. " +
			"Use it whenever the user asks to clone, copy, mirror or duplicate a site (\"clone https://…\"): never rebuild a " +
			"site by hand when the user wants it exactly. For a design taken after a site, not a copy, use look_at_site. " +
			"Public websites only. The copy is the site's built output: serve its folder as the site's root.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"url": map[string]any{
					"type":        "string",
					"description": "The site's address, e.g. https://ileri.wtf",
				},
				"into": map[string]any{
					"type":        "string",
					"description": "The folder for the copy, named as in write_file, e.g. my-site. Default: the open project's folder",
				},
				"pages": map[string]any{
					"type":        "integer",
					"description": "How many of the site's pages to copy, following its links (default 1, the page at url; up to 30)",
				},
			},
			"required": []string{"url"},
		},
		ExecuteContext: func(ctx context.Context, args map[string]any) Result {
			return r.runCloneSite(ctx, args)
		},
		Execute: func(args map[string]any) Result {
			return r.runCloneSite(context.Background(), args)
		},
	}
}

func (r *Registry) runCloneSite(ctx context.Context, args map[string]any) Result {
	raw := strings.TrimSpace(argString(args, "url"))
	if raw == "" {
		return Result{Error: "url is required: the website to copy, e.g. https://example.com"}
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	if err := siteAccess.check(raw); err != nil {
		return Result{Error: fmt.Sprintf("can't open %s: %v. clone_site copies public websites only", raw, err)}
	}
	if browser.Find() == "" {
		return Result{Error: "can't copy the site: " + browser.ErrNotFound.Error()}
	}
	into := strings.Trim(filepath.ToSlash(strings.TrimSpace(argString(args, "into"))), "/")
	if into == "" || into == "." {
		into = r.ActiveProjectName()
	}
	if into == "" {
		into = folderForSite(raw)
	}
	if err := r.checkProjectScope(into + "/index.html"); err != nil {
		return Result{Error: err.Error()}
	}
	if isGitInternal(into) {
		return Result{Error: "the copy can't go inside .git"}
	}

	ctx, cancel := context.WithTimeout(ctx, 8*time.Minute)
	defer cancel()
	mirror, err := browser.MirrorSite(ctx, raw, browser.MirrorOptions{Dial: siteAccess.dial, MaxPages: intArg(args, "pages", 1)})
	if err != nil {
		return Result{Error: fmt.Sprintf("couldn't copy %s: %v", raw, err)}
	}

	step := steps.Start(ctx, "Writing the copy")
	dir, written, notWritten := r.writeFiles(into, mirror.Files)
	if dir == "" {
		return Result{Error: fmt.Sprintf("couldn't write the copy of %s: %s", raw, strings.Join(notWritten, "; "))}
	}
	r.recordClone(dir, mirror.URL)
	step.Done("Wrote the copy", fmt.Sprintf("%d %s", len(written), pick(len(written), "file", "files")))

	var b strings.Builder
	fmt.Fprintf(&b, "Copied %s into %s/: %s.\n", mirror.URL, dir, describeFiles(written))
	if len(mirror.Pages) > 1 {
		fmt.Fprintf(&b, "Pages: %s.\n", strings.Join(mirror.Pages, ", "))
	}
	if hosts := otherHosts(mirror, written); len(hosts) > 0 {
		fmt.Fprintf(&b, "Files from %s are in %s/_ext/, and the links to them point there now.\n", strings.Join(hosts, ", "), dir)
	}
	if len(mirror.Trackers) > 0 {
		fmt.Fprintf(&b, "Left out analytics and tracking: %s.\n", strings.Join(mirror.Trackers, ", "))
	}
	if data := dataFiles(written); len(data) > 0 {
		fmt.Fprintf(&b, "Kept what %s returned when copied; in the copy it stays as it was then.\n", strings.Join(data, ", "))
	}
	if len(notWritten) > 0 {
		fmt.Fprintf(&b, "Couldn't write %d %s: %s.\n", len(notWritten), pick(len(notWritten), "file", "files"), strings.Join(firstN(notWritten, 8), "; "))
	}
	if len(mirror.Blocked) > 0 {
		fmt.Fprintf(&b, "The site tried to reach %s on this computer or a private network, and SpinUI blocked it.\n", strings.Join(mirror.Blocked, ", "))
	}

	res := Result{}
	absDir, err := r.workspace.Resolve(dir)
	if err == nil {
		r.compareClone(ctx, &b, &res, mirror, absDir)
	}

	fmt.Fprintf(&b, "\nTo view it, serve %s/ as the site's root (check_page with path %q, or run: python3 -m http.server 8000 --directory %s). "+
		"Opening the HTML as a file won't work: the site uses paths from its root.\n", dir, dir+"/"+mirror.Pages[0], dir)
	b.WriteString("This is the site's built output, not its source code: keep it as it is, and change a file only where the user asks for a change. " +
		"Don't rebuild any of it by hand, and don't \"fix\" its colours or sizes to pass a check: the original is the reference. " +
		"Its logo, images and text belong to the site's owner: fine for the user's own site, for reference or for study; before the user " +
		"publishes it as their own, those need replacing, so say so once.")
	res.Output = b.String()
	return res
}

// writeFiles writes files under folder into, where write_file would put
// them, with undo snapshots. It returns the folder as a workspace path ("" if
// nothing was written), the files written, and why the others weren't.
func (r *Registry) writeFiles(into string, files []*browser.MirrorFile) (dir string, written []*browser.MirrorFile, notWritten []string) {
	for _, f := range files {
		wsPath := into + "/" + f.Path
		mapped, _, err := r.mapProjectPath(wsPath)
		if err == nil {
			err = checkWritablePath(mapped)
		}
		var abs string
		if err == nil {
			abs, err = r.workspace.Resolve(mapped)
		}
		if err == nil {
			r.SnapshotBeforeWrite(mapped)
			if err = os.MkdirAll(filepath.Dir(abs), 0o755); err == nil {
				err = writeFileAtomic(abs, f.Data, 0o644)
			}
		}
		if err != nil {
			notWritten = append(notWritten, fmt.Sprintf("%s (%v)", f.Path, err))
			continue
		}
		if dir == "" {
			dir = strings.TrimSuffix(strings.TrimSuffix(mapped, f.Path), "/")
		}
		written = append(written, f)
	}
	return dir, written, notWritten
}

// compareClone serves the copy and compares it with the original, and puts
// what it found, and the pictures, in the result.
func (r *Registry) compareClone(ctx context.Context, b *strings.Builder, res *Result, mirror *browser.Mirror, absDir string) {
	base, stop, err := serveDir(absDir)
	if err != nil {
		fmt.Fprintf(b, "\nCouldn't serve the copy to compare it: %v\n", err)
		return
	}
	defer stop()
	page := strings.TrimSuffix(mirror.Pages[0], "index.html")
	cmp, err := browser.CompareCopy(ctx, mirror.URL, base+"/"+(&url.URL{Path: page}).EscapedPath(), browser.CompareOptions{Dial: siteAccess.dial})
	if err != nil {
		fmt.Fprintf(b, "\nCouldn't compare the copy with the original: %v\n", err)
		return
	}
	b.WriteString("\nThe copy next to the original, in a browser (share of pixels that differ):\n")
	for _, v := range cmp.Views {
		var spots []string
		for _, s := range v.Spots {
			spots = append(spots, fmt.Sprintf("%s %.1f%%", s.Label, s.Diff*100))
		}
		height := fmt.Sprintf("page %dpx tall", v.OriginalHeight)
		if v.CopyHeight != v.OriginalHeight {
			height = fmt.Sprintf("page %dpx tall, the copy %dpx", v.OriginalHeight, v.CopyHeight)
		}
		fmt.Fprintf(b, "- %s: %s (%s)\n", v.Viewport.Name, strings.Join(spots, ", "), height)
	}
	_, worst := cmp.Worst()
	switch {
	case worst.Diff <= 0.02:
		b.WriteString("They look the same. Small differences come from things that change on their own: a clock, an animation, a random pick.\n")
	case worst.Diff <= 0.08:
		b.WriteString("They look nearly the same. Compare the pictures: the difference may be something that changes on its own (a clock, an animation, a carousel).\n")
	default:
		b.WriteString("They differ. Compare the pictures to see where, and look at what's missing below.\n")
	}
	if len(cmp.Missing) > 0 {
		fmt.Fprintf(b, "Missing from the copy (asked for, not found): %s\n", strings.Join(firstN(cmp.Missing, 15), ", "))
	} else {
		b.WriteString("Nothing the copy asks for is missing.\n")
	}
	if len(cmp.Live) > 0 {
		fmt.Fprintf(b, "The copy still loads from %s (embedded frames, or addresses its scripts build as they run), so those parts need the internet.\n", strings.Join(cmp.Live, ", "))
	}
	if len(cmp.Errors) > 0 {
		fmt.Fprintf(b, "Script errors on the copy that the original doesn't have: %s\n", strings.Join(firstN(cmp.Errors, 5), "; "))
	}

	add := func(label string, jpeg []byte) {
		if len(jpeg) > 0 && len(res.Images) < 6 {
			res.Images = append(res.Images, Image{Path: label, MimeType: "image/jpeg", DataURL: "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpeg)})
		}
	}
	for _, v := range cmp.Views {
		if len(v.Spots) > 0 {
			add(fmt.Sprintf("the original at %s size, top", v.Viewport.Name), v.Spots[0].Original)
			add(fmt.Sprintf("the copy at %s size, top", v.Viewport.Name), v.Spots[0].Copy)
		}
	}
	if worstView, worst := cmp.Worst(); worst.Diff > 0.02 && worst.Label != "top" {
		add(fmt.Sprintf("the original at %s size, %s", worstView.Viewport.Name, worst.Label), worst.Original)
		add(fmt.Sprintf("the copy at %s size, %s", worstView.Viewport.Name, worst.Label), worst.Copy)
	}
}

// copyDial is how a copy of a website is opened in a browser: its pages
// reach the server they're served from on this computer, and public
// websites, and nothing else here or on the local network. The scripts in
// a copy are the site's, not the project's.
func copyDial(pageURL string) func(ctx context.Context, network, addr string) (net.Conn, error) {
	server := ""
	if u, err := url.Parse(pageURL); err == nil {
		server = u.Host
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		if server != "" && addr == server {
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		}
		return siteAccess.dial(ctx, network, addr)
	}
}

// folderForSite names a new folder for a copy of a site: ileri.wtf → ileri-wtf.
func folderForSite(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return "site-copy"
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	return strings.ReplaceAll(host, ".", "-")
}

// describeFiles counts a copy's files by kind: "48 files (1.6 MB): 1 page, 11 scripts, …".
func describeFiles(files []*browser.MirrorFile) string {
	var total int64
	kinds := map[string]int{}
	for _, f := range files {
		total += int64(len(f.Data))
		kinds[fileKind(f)]++
	}
	order := []string{"page", "script", "stylesheet", "font", "image", "audio file", "video", "data file", "other file"}
	var parts []string
	for _, k := range order {
		if n := kinds[k]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, pick(n, k, k+"s")))
		}
	}
	return fmt.Sprintf("%d %s (%s): %s", len(files), pick(len(files), "file", "files"), humanBytes(total), strings.Join(parts, ", "))
}

func fileKind(f *browser.MirrorFile) string {
	ext := strings.ToLower(path.Ext(f.Path))
	switch {
	case f.Type == "text/html":
		return "page"
	case strings.Contains(f.Type, "javascript") || ext == ".js" || ext == ".mjs":
		return "script"
	case f.Type == "text/css" || ext == ".css":
		return "stylesheet"
	case strings.HasPrefix(f.Type, "font/") || ext == ".woff2" || ext == ".woff" || ext == ".ttf" || ext == ".otf":
		return "font"
	case strings.HasPrefix(f.Type, "image/"):
		return "image"
	case strings.HasPrefix(f.Type, "audio/"):
		return "audio file"
	case strings.HasPrefix(f.Type, "video/"):
		return "video"
	case strings.Contains(f.Type, "json") || strings.Contains(f.Type, "xml") || f.Type == "text/plain":
		return "data file"
	}
	return "other file"
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n>>10)
	}
	return fmt.Sprintf("%d bytes", n)
}

// otherHosts are the hosts besides the site's own that the copy took files from.
func otherHosts(m *browser.Mirror, files []*browser.MirrorFile) []string {
	site, _ := url.Parse(m.URL)
	seen := map[string]bool{}
	for _, f := range files {
		if u, err := url.Parse(f.URL); err == nil && site != nil && !strings.EqualFold(u.Host, site.Host) {
			seen[u.Host] = true
		}
	}
	var out []string
	for h := range seen {
		out = append(out, h)
	}
	sort.Strings(out)
	return out
}

// dataFiles are the site's own data that its scripts fetched, frozen in the copy.
func dataFiles(files []*browser.MirrorFile) []string {
	var out []string
	for _, f := range files {
		if strings.Contains(f.Type, "json") && !strings.HasPrefix(f.Path, "_ext/") && !strings.HasSuffix(f.Path, ".webmanifest") && !strings.Contains(f.Path, "manifest") {
			out = append(out, "/"+f.Path)
		}
	}
	return firstN(out, 6)
}

func firstN(list []string, n int) []string {
	if len(list) <= n {
		return list
	}
	return append(append([]string{}, list[:n]...), fmt.Sprintf("and %d more", len(list)-n))
}

// recordClone notes, in the project's .spinui/, that folder dir is a copy of
// a site.
func (r *Registry) recordClone(dir, site string) {
	project, rest, ok := splitProjectRel(dir + "/")
	if !ok {
		return
	}
	rest = strings.Trim(rest, "/")
	projectAbs, err := r.workspace.Resolve(project)
	if err != nil {
		return
	}
	recordPath := filepath.Join(projectAbs, ".spinui", cloneRecordFile)
	records := map[string]cloneRecord{}
	if data, err := os.ReadFile(recordPath); err == nil {
		_ = json.Unmarshal(data, &records)
	}
	records[rest] = cloneRecord{URL: site, At: time.Now().UTC().Format(time.RFC3339)}
	data, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return
	}
	if os.MkdirAll(filepath.Dir(recordPath), 0o755) == nil {
		_ = writeFileAtomic(recordPath, append(data, '\n'), 0o644)
	}
}

// ClonedFrom returns the website a file's folder is a copy of, made by
// clone_site, or "" when it isn't one.
func (r *Registry) ClonedFrom(path string) string {
	path = strings.Trim(filepath.ToSlash(strings.TrimSpace(path)), "/")
	project := r.ProjectForPath(path)
	if project == "" {
		return ""
	}
	rest := path
	if path == project {
		rest = ""
	} else if p, after, ok := splitProjectRel(path); ok && p == project {
		rest = after
	}
	projectAbs, err := r.workspace.Resolve(project)
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(projectAbs, ".spinui", cloneRecordFile))
	if err != nil {
		return ""
	}
	records := map[string]cloneRecord{}
	if json.Unmarshal(data, &records) != nil {
		return ""
	}
	for folder, rec := range records {
		if folder == "" || rest == folder || strings.HasPrefix(rest, folder+"/") {
			return rec.URL
		}
	}
	return ""
}
