package tools

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"spinui/internal/browser"
)

// WritePlan saves a plan as .spinui/plan.md, with the plan.json and
// progress.json the agent resumes from.
func WritePlan(projectAbs, content string) error {
	dir := filepath.Join(projectAbs, ".spinui")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "plan.md"), []byte(content), 0o644); err != nil {
		return err
	}
	writePlanCheckpoint(projectAbs, content)
	writePlanJSON(projectAbs, content)
	return nil
}

// PlanSnapshotDir is where a plan's snapshots are kept, under .spinui/.
const PlanSnapshotDir = "plan"

// planShot takes the picture for a snapshot: of a public website (site) or a
// page of the project or this computer (page, url). Tests swap it.
var planShot = func(ctx context.Context, r *Registry, site, page, pageURL string, vp browser.Viewport) ([]byte, string, error) {
	views := []browser.Viewport{vp}
	if site != "" {
		if err := siteAccess.check(site); err != nil {
			return nil, "", fmt.Errorf("can't open %s: %v. Snapshots of websites are of public ones only; for a page on this computer, pass page or a localhost url", site, err)
		}
		if browser.Find() == "" {
			return nil, "", errors.New(browser.ErrNotFound.Error())
		}
		look, err := browser.LookAt(ctx, site, browser.LookOptions{Dial: siteAccess.dial, Views: views})
		if err != nil {
			return nil, "", err
		}
		if len(look.Views) == 0 || len(look.Views[0].Screenshot) == 0 {
			return nil, "", errors.New("the browser took no picture")
		}
		label := site
		if look.Design != nil && look.Design.Title != "" {
			label = look.Design.Title
		}
		return look.Views[0].Screenshot, label, nil
	}
	size := "desktop"
	if vp.Mobile {
		size = "phone"
	}
	check, err := r.CheckPageWith(ctx, page, pageURL, size, browser.Options{})
	if err != nil {
		return nil, "", err
	}
	if len(check.Views) == 0 || len(check.Views[0].Screenshot) == 0 {
		return nil, "", errors.New("the browser took no picture")
	}
	label := check.Page
	if t := check.Views[0].Title; t != "" {
		label = t
	}
	return check.Views[0].Screenshot, label, nil
}

var snapSlugRe = regexp.MustCompile(`[^a-z0-9]+`)

// snapshotName is a file name for a snapshot that isn't taken yet.
func snapshotName(dir, label string) string {
	base := strings.Trim(snapSlugRe.ReplaceAllString(strings.ToLower(label), "-"), "-")
	if len(base) > 48 {
		base = strings.Trim(base[:48], "-")
	}
	if base == "" {
		base = "snapshot"
	}
	name := base + ".jpg"
	for i := 2; ; i++ {
		if _, err := os.Stat(filepath.Join(dir, name)); os.IsNotExist(err) {
			return name
		}
		name = fmt.Sprintf("%s-%d.jpg", base, i)
	}
}

// planSnapshot saves a picture for the plan in .spinui/plan/ and returns
// the markdown that shows it.
func (r *Registry) planSnapshot(ctx context.Context, projectAbs string, args map[string]any) Result {
	site := strings.TrimSpace(argString(args, "url"))
	page := strings.TrimSpace(argString(args, "page"))
	caption := strings.TrimSpace(argString(args, "caption"))
	vp := browser.Desktop
	if s := strings.ToLower(strings.TrimSpace(argString(args, "size"))); s == "phone" || s == "mobile" {
		vp = browser.Phone
	}
	pageURL := ""
	if site != "" {
		if !strings.Contains(site, "://") {
			site = "https://" + site
		}
		if u, err := url.Parse(site); err == nil && isLocalHost(u.Hostname()) {
			pageURL, site = site, "" // a page served on this computer
		}
	}
	if site == "" && pageURL == "" && page == "" {
		page = "" // the project's main page
	}

	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	shot, label, err := planShot(ctx, r, site, page, pageURL, vp)
	if err != nil {
		return Result{Error: "couldn't take the snapshot: " + err.Error()}
	}
	if caption == "" {
		caption = label
		if vp.Mobile {
			caption += " (phone)"
		}
	}
	dir := filepath.Join(projectAbs, ".spinui", PlanSnapshotDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Result{Error: err.Error()}
	}
	name := snapshotName(dir, caption)
	if err := os.WriteFile(filepath.Join(dir, name), shot, 0o644); err != nil {
		return Result{Error: err.Error()}
	}
	line := fmt.Sprintf("![%s](%s/%s)", strings.ReplaceAll(caption, "]", ")"), PlanSnapshotDir, name)
	return Result{
		Output: fmt.Sprintf("Saved a %s snapshot as .spinui/%s/%s. Put this line in the plan where it belongs "+
			"(with manage_plan action=\"set\"), and SpinUI shows the picture there in the browser:\n\n%s", vp.Name, PlanSnapshotDir, name, line),
		Images: []Image{{
			Path:     caption,
			MimeType: "image/jpeg",
			DataURL:  "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(shot),
		}},
	}
}
