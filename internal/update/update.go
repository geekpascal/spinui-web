// Package update finds newer SpinUI releases on GitHub and replaces the
// spinui binary with one: by itself in the background (auto.go), or when the
// user runs `spinui update`.
//
// Checking sends one unauthenticated request to GitHub's API, at most once a
// day, carrying nothing about the user beyond what any HTTP request does. When
// the API refuses, as it does after 60 requests an hour from one address, the
// release page's redirect answers instead.
// SPINUI_NO_UPDATE_CHECK=1 turns the automatic check off, and with it
// installing by itself; SPINUI_NO_AUTO_UPDATE=1 keeps the check but only
// says a release is available. `spinui update` works either way. Installing
// downloads the release archive for this platform, verifies it against the
// release's checksums.txt, runs it once, and moves it over the current
// binary. A running spinui is never restarted by itself: the new version
// starts with the next restart.
package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"spinui/internal/config"
)

// Repo is where releases come from. It is fixed: nothing a request sends can
// make SpinUI download from anywhere else.
const Repo = "geekpascal/spinui-web"

// apiBase is GitHub's API and webBase its website; tests point them at a
// stand-in.
var (
	apiBase = "https://api.github.com"
	webBase = "https://github.com"
)

const (
	// checkEvery is how old the saved answer may get before GitHub is asked
	// again: a new release reaches a running spinui or IDE within the hour.
	// It is a little under an hour so each hourly look asks, even when the
	// last ask finished a moment after its look began. Unauthenticated, the
	// API allows 60 asks an hour from one address.
	checkEvery  = 55 * time.Minute
	maxDownload = 200 << 20
)

// Release is the part of GitHub's release object SpinUI uses.
type Release struct {
	Tag    string  `json:"tag_name"`
	URL    string  `json:"html_url"`
	Assets []Asset `json:"assets"`
}

// Asset is one file attached to a release.
type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

// Status is what the UIs show about updates.
type Status struct {
	Current   string    `json:"current"`
	Latest    string    `json:"latest,omitempty"`
	URL       string    `json:"url,omitempty"` // release notes
	Available bool      `json:"available"`     // Latest is newer than Current
	Enabled   bool      `json:"enabled"`       // the automatic check is on
	Auto      bool      `json:"auto"`          // releases install by themselves
	CheckedAt time.Time `json:"checkedAt,omitempty"`
	// Notify is true when the UIs should mention the update unprompted:
	// automatic checks are on, a newer release exists, and this binary is a
	// release (a source build's version can't be compared).
	Notify bool `json:"notify"`
}

// Enabled reports whether automatic checks are on.
func Enabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("SPINUI_NO_UPDATE_CHECK")))
	return v == "" || v == "0" || v == "false" || v == "no"
}

var releaseRE = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)$`)

// IsRelease reports whether a version string is a release tag (v1.2.3), as
// opposed to a source build such as "5ca97f4", "v0.1.0-3-gabc123" or "dev".
func IsRelease(v string) bool { return releaseRE.MatchString(strings.TrimSpace(v)) }

// buildRE matches what `git describe --tags --dirty` gives a source build:
// v1.2.3, v1.2.3-4-gabc1234 (4 commits after v1.2.3), either with -dirty.
var buildRE = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)(-\d+-g[0-9a-f]+)?(-dirty)?$`)

// Newer reports whether release tag a is newer than version b. b may be a
// release or a source build: v0.2.0-3-gabc1234 counts as v0.2.0 plus three
// commits, so release v0.2.0 is not newer than it, and v0.2.1 is. A source
// build with no tag in its version ("dev", "5ca97f4") can't be compared, and
// any release counts as newer. a must be a release tag.
func Newer(a, b string) bool {
	pa, okA := parse(a)
	if !okA {
		return false
	}
	pb, okB := baseOf(b)
	if !okB {
		return true
	}
	for i := range pa {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

// baseOf is the release a version is built on: v0.2.0 for v0.2.0-3-gabc.
func baseOf(v string) ([3]int, bool) {
	m := buildRE.FindStringSubmatch(strings.TrimSpace(v))
	if m == nil {
		return [3]int{}, false
	}
	var out [3]int
	for i := range out {
		out[i], _ = strconv.Atoi(m[i+1])
	}
	return out, true
}

// AheadOf reports whether current is a source build of latest or later, such
// as v0.2.1-4-gabc1234 when the latest release is v0.2.1: installing that
// release would go backwards.
func AheadOf(current, latest string) bool {
	if IsRelease(current) {
		return false
	}
	if _, ok := baseOf(current); !ok {
		return false
	}
	return !Newer(latest, current)
}

func parse(v string) ([3]int, bool) {
	m := releaseRE.FindStringSubmatch(strings.TrimSpace(v))
	if m == nil {
		return [3]int{}, false
	}
	var out [3]int
	for i := range out {
		out[i], _ = strconv.Atoi(m[i+1])
	}
	return out, true
}

type cached struct {
	CheckedAt time.Time `json:"checkedAt"`
	Latest    string    `json:"latest"`
	URL       string    `json:"url"`
}

func cachePath() (string, error) { return config.Path("update-check.json") }

func readCache() (cached, bool) {
	path, err := cachePath()
	if err != nil {
		return cached{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return cached{}, false
	}
	var c cached
	if json.Unmarshal(data, &c) != nil || c.Latest == "" {
		return cached{}, false
	}
	return c, true
}

func writeCache(c cached) {
	path, err := cachePath()
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	data, _ := json.Marshal(c)
	_ = os.WriteFile(path, data, 0o600)
}

// Check returns the update status. Unless force is set, it asks GitHub only
// when automatic checks are on, this binary is a release, and the saved
// answer is about an hour old (checkEvery); otherwise it uses the saved
// answer.
func Check(ctx context.Context, current string, force bool) (Status, error) {
	st := Status{Current: current, Enabled: Enabled(), Auto: AutoEnabled()}
	c, ok := readCache()
	auto := st.Enabled && IsRelease(current)
	if force || (auto && (!ok || time.Since(c.CheckedAt) > checkEvery)) {
		rel, err := fetchLatest(ctx, current)
		if err != nil {
			if ok {
				st.fill(c)
			}
			return st, err
		}
		remember(rel)
		c = cached{CheckedAt: time.Now().UTC(), Latest: rel.Tag, URL: rel.URL}
		writeCache(c)
		ok = true
	}
	if ok {
		st.fill(c)
	}
	return st, nil
}

func (st *Status) fill(c cached) {
	st.Latest, st.URL, st.CheckedAt = c.Latest, c.URL, c.CheckedAt
	// A source build is offered the latest release only when that release is
	// newer than the one it was built on. Never offer to go backwards.
	st.Available = Newer(c.Latest, st.Current)
	st.Notify = st.Enabled && st.Available && IsRelease(st.Current)
}

// stallTimeout is how long a download may go without receiving a byte before
// it is given up. There is no limit on the whole download: a slow connection
// still finishes, only a stuck one fails. Callers bound the total with ctx.
var stallTimeout = 60 * time.Second

func httpClient() *http.Client {
	return &http.Client{Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		IdleConnTimeout:       90 * time.Second,
	}}
}

// Progress reports a download's bytes so far and its total size (0 when the
// server doesn't say).
type Progress func(done, total int64)

func get(ctx context.Context, url, version string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "spinui/"+version)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, newHTTPError(url, resp)
	}
	return resp, nil
}

// httpError is an answer other than 200 OK. When it is GitHub's rate limit,
// reset says when the limit lifts.
type httpError struct {
	url    string
	status int
	reset  time.Time
}

func (e *httpError) Error() string { return fmt.Sprintf("%s: HTTP %d", e.url, e.status) }

func newHTTPError(url string, resp *http.Response) *httpError {
	e := &httpError{url: url, status: resp.StatusCode}
	if e.status != http.StatusForbidden && e.status != http.StatusTooManyRequests {
		return e
	}
	if resp.Header.Get("X-RateLimit-Remaining") == "0" {
		if unix, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil {
			e.reset = time.Unix(unix, 0)
		}
	}
	if secs, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && secs >= 0 {
		e.reset = time.Now().Add(time.Duration(secs) * time.Second)
	}
	return e
}

// recent is the last release found, which Latest reuses for a couple of
// minutes: checking and then installing asks GitHub once, not twice.
var recent struct {
	sync.Mutex
	key string // which GitHub it came from (tests use several)
	at  time.Time
	rel Release
}

const reuseFor = 2 * time.Minute

func remember(rel Release) {
	recent.Lock()
	defer recent.Unlock()
	recent.key, recent.at, recent.rel = apiBase+" "+webBase, time.Now(), rel
}

// Latest returns the newest release (pre-releases excluded), asking GitHub
// unless it did so in the last couple of minutes.
func Latest(ctx context.Context, current string) (Release, error) {
	recent.Lock()
	if recent.key == apiBase+" "+webBase && time.Since(recent.at) < reuseFor {
		rel := recent.rel
		recent.Unlock()
		return rel, nil
	}
	recent.Unlock()
	rel, err := fetchLatest(ctx, current)
	if err != nil {
		return Release{}, err
	}
	remember(rel)
	return rel, nil
}

// fetchLatest asks GitHub's API for the newest release. The API allows 60
// unauthenticated requests an hour from one address, which a shared office
// network or a CI runner can use up, so when it refuses, the release page's
// redirect answers instead.
func fetchLatest(ctx context.Context, current string) (Release, error) {
	rel, apiErr := latestFromAPI(ctx, current)
	if apiErr == nil {
		return rel, nil
	}
	rel, err := latestFromPage(ctx, current)
	if err == nil {
		return rel, nil
	}
	var limited *httpError
	if errors.As(apiErr, &limited) && !limited.reset.IsZero() {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // the reason, without the method and URL
		}
		return Release{}, fmt.Errorf("GitHub is limiting requests from this network until %s (60 an hour without signing in), and its release page couldn't be reached either: %v",
			limited.reset.Local().Format("15:04"), err)
	}
	return Release{}, fmt.Errorf("could not check for updates: %w", apiErr)
}

func latestFromAPI(ctx context.Context, current string) (Release, error) {
	resp, err := get(ctx, apiBase+"/repos/"+Repo+"/releases/latest", current)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	var rel Release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return Release{}, fmt.Errorf("could not read the release list: %w", err)
	}
	if !IsRelease(rel.Tag) {
		return Release{}, fmt.Errorf("the latest release %q is not a version tag", rel.Tag)
	}
	return rel, nil
}

// latestFromPage reads the newest release from where the website's
// /releases/latest redirects (…/releases/tag/v1.2.3), as the installers do.
// The download links follow from the tag; checksums.txt still vouches for
// what they serve.
func latestFromPage(ctx context.Context, current string) (Release, error) {
	page := webBase + "/" + Repo + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, page, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("User-Agent", "spinui/"+current)
	client := httpClient()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return Release{}, err
	}
	resp.Body.Close()
	loc, err := resp.Location()
	if err != nil {
		return Release{}, newHTTPError(page, resp)
	}
	_, tag, _ := strings.Cut(loc.Path, "/"+Repo+"/releases/tag/")
	if !IsRelease(tag) {
		return Release{}, fmt.Errorf("%s led to %s, not a release", page, loc)
	}
	files := webBase + "/" + Repo + "/releases/download/" + tag + "/"
	return Release{
		Tag: tag,
		URL: webBase + "/" + Repo + "/releases/tag/" + tag,
		Assets: []Asset{
			{Name: AssetName(), URL: files + AssetName()},
			{Name: "checksums.txt", URL: files + "checksums.txt"},
		},
	}, nil
}

// AssetName is the archive this platform downloads.
func AssetName() string { return assetName(runtime.GOOS, runtime.GOARCH) }

func assetName(goos, goarch string) string {
	if goos == "windows" {
		return "spinui_windows_" + goarch + ".zip"
	}
	return "spinui_" + goos + "_" + goarch + ".tar.gz"
}

// Target is the binary an install replaces: the running spinui, with
// symlinks resolved.
func Target() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

// Install downloads rel for this platform, verifies it, and replaces target
// with it. It returns the version the new binary reports.
func Install(ctx context.Context, rel Release, target, current string) (string, error) {
	return install(ctx, rel, target, current, runtime.GOOS, nil)
}

// InstallWithProgress is Install, reporting the archive download's progress.
func InstallWithProgress(ctx context.Context, rel Release, target, current string, progress Progress) (string, error) {
	return install(ctx, rel, target, current, runtime.GOOS, progress)
}

// stagingPattern names the downloaded binary while its version is checked.
// Windows refuses to start a program without a manifest whose name contains
// "update", "setup" or "install" unless it is elevated (installer detection),
// and builds from before spinui.exe had a manifest may still be installed
// this way, so the name avoids those words.
const stagingPattern = ".spinui-new-*.exe"

func install(ctx context.Context, rel Release, target, current, goos string, progress Progress) (string, error) {
	windows := goos == "windows"
	var archive, sums *Asset
	for i := range rel.Assets {
		switch rel.Assets[i].Name {
		case assetName(goos, runtime.GOARCH):
			archive = &rel.Assets[i]
		case "checksums.txt":
			sums = &rel.Assets[i]
		}
	}
	if archive == nil {
		return "", fmt.Errorf("release %s has no build for %s/%s", rel.Tag, goos, runtime.GOARCH)
	}
	if sums == nil {
		return "", fmt.Errorf("release %s has no checksums.txt, so its download can't be verified", rel.Tag)
	}

	// Fail before downloading if the binary's folder can't be written. The
	// .exe suffix lets Windows run the new binary for its version check.
	dir := filepath.Dir(target)
	tmp, err := os.CreateTemp(dir, stagingPattern)
	if err != nil {
		return "", fmt.Errorf("can't write to %s (%v). Reinstall with the installer, or run spinui update with permission to write there", dir, err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath) // no-op once renamed into place
	defer tmp.Close()

	want, err := expectedSum(ctx, sums.URL, archive.Name, current)
	if err != nil {
		return "", err
	}
	data, err := downloadWith(ctx, archive.URL, current, progress)
	if err != nil {
		return "", err
	}
	got := sha256.Sum256(data)
	if hex.EncodeToString(got[:]) != want {
		return "", fmt.Errorf("%s does not match the SHA-256 published with %s, so it was not installed", archive.Name, rel.Tag)
	}
	var bin []byte
	if strings.HasSuffix(archive.Name, ".zip") {
		bin, err = extractFromZip(data, "spinui.exe")
	} else {
		bin, err = extractBinary(data)
	}
	if err != nil {
		return "", err
	}
	if _, err := tmp.Write(bin); err != nil {
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Chmod(tmpPath, 0o755); err != nil {
		return "", err
	}
	out, err := exec.CommandContext(ctx, tmpPath, "version").Output()
	if err != nil {
		return "", fmt.Errorf("the downloaded spinui does not run on this machine: %v", err)
	}
	version := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(out)), "spinui"))
	if err := replaceBinary(tmpPath, target, windows); err != nil {
		return "", err
	}
	return version, nil
}

// replaceBinary moves the new binary into place. Elsewhere a rename over the
// old file is enough: a running spinui keeps its old file, and macOS kills a
// binary whose file changes under it. Windows won't replace a running .exe
// but lets it be renamed, so the old one is moved aside first and deleted by
// CleanupOld the next time SpinUI starts.
func replaceBinary(tmpPath, target string, windows bool) error {
	if !windows {
		return os.Rename(tmpPath, target)
	}
	aside := ""
	if _, err := os.Stat(target); err == nil {
		aside = fmt.Sprintf("%s.old-%d", target, time.Now().UnixNano())
		if err := os.Rename(target, aside); err != nil {
			return fmt.Errorf("can't move the old %s aside: %w", filepath.Base(target), err)
		}
	}
	if err := os.Rename(tmpPath, target); err != nil {
		if aside != "" {
			_ = os.Rename(aside, target) // put the old one back
		}
		return err
	}
	return nil
}

// CleanupOld deletes binaries a Windows update moved aside. Ones still
// running can't be deleted yet and are left for next time.
func CleanupOld() {
	if target, err := Target(); err == nil {
		cleanupOld(target)
	}
}

func cleanupOld(target string) {
	old, _ := filepath.Glob(target + ".old-*")
	for _, f := range old {
		_ = os.Remove(f)
	}
}

// extractFromZip returns the named file at the top of a zip archive.
func extractFromZip(archive []byte, name string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, fmt.Errorf("release archive is not a zip: %w", err)
	}
	for _, f := range zr.File {
		if filepath.Clean(f.Name) != name || f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("release archive is damaged: %w", err)
		}
		defer rc.Close()
		return io.ReadAll(io.LimitReader(rc, maxDownload))
	}
	return nil, fmt.Errorf("release archive has no %s", name)
}

func download(ctx context.Context, url, current string) ([]byte, error) {
	return downloadWith(ctx, url, current, nil)
}

func downloadWith(ctx context.Context, url, current string, progress Progress) ([]byte, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	resp, err := get(ctx, url, current)
	if err != nil {
		return nil, fmt.Errorf("download failed: %w", err)
	}
	defer resp.Body.Close()

	// Give up only when no data arrives for stallTimeout.
	var stalled atomic.Bool
	watchdog := time.AfterFunc(stallTimeout, func() { stalled.Store(true); cancel() })
	defer watchdog.Stop()
	body := &progressReader{r: resp.Body, total: resp.ContentLength, progress: progress, onData: func() { watchdog.Reset(stallTimeout) }}

	data, err := io.ReadAll(io.LimitReader(body, maxDownload+1))
	if err != nil {
		if stalled.Load() {
			return nil, fmt.Errorf("download stalled: no data for %v; check your connection and try again", stallTimeout)
		}
		return nil, fmt.Errorf("download failed: %w", err)
	}
	if len(data) > maxDownload {
		return nil, errors.New("download is unexpectedly large")
	}
	return data, nil
}

func expectedSum(ctx context.Context, url, name, current string) (string, error) {
	data, err := download(ctx, url, current)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name {
			return strings.ToLower(fields[0]), nil
		}
	}
	return "", fmt.Errorf("checksums.txt lists no %s", name)
}

// extractBinary returns the spinui file at the top of a release archive.
func extractBinary(archive []byte) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, fmt.Errorf("release archive is not gzip: %w", err)
	}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil, errors.New("release archive has no spinui binary")
		}
		if err != nil {
			return nil, fmt.Errorf("release archive is damaged: %w", err)
		}
		if hdr.Typeflag == tar.TypeReg && filepath.Clean(hdr.Name) == "spinui" {
			return io.ReadAll(io.LimitReader(tr, maxDownload))
		}
	}
}

// The binary this process started from, so InstalledUpdate can tell when an
// update has replaced it on disk.
var startup struct {
	sync.Mutex
	path       string
	modTime    time.Time
	size       int64
	checkedMod time.Time
	version    string
}

// RecordStartup notes the spinui binary this process is running.
func RecordStartup() {
	path, err := Target()
	if err != nil {
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		return
	}
	startup.Lock()
	startup.path, startup.modTime, startup.size = path, info.ModTime(), info.Size()
	startup.Unlock()
}

// InstalledUpdate reports the version of the spinui now on disk when it is no
// longer the one this process started from, e.g. after `spinui update` or a
// reinstall. The running process keeps the old code until it restarts.
func InstalledUpdate() (string, bool) {
	startup.Lock()
	defer startup.Unlock()
	if startup.path == "" {
		return "", false
	}
	info, err := os.Stat(startup.path)
	if err != nil || (info.ModTime().Equal(startup.modTime) && info.Size() == startup.size) {
		return "", false
	}
	if !info.ModTime().Equal(startup.checkedMod) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, startup.path, "version").Output()
		startup.version = ""
		if err == nil {
			startup.version = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(out)), "spinui"))
		}
		startup.checkedMod = info.ModTime()
	}
	return startup.version, startup.version != ""
}

// progressReader counts bytes as they arrive.
type progressReader struct {
	r        io.Reader
	done     int64
	total    int64
	progress Progress
	onData   func()
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.done += int64(n)
		if p.onData != nil {
			p.onData()
		}
		if p.progress != nil {
			total := p.total
			if total < 0 {
				total = 0
			}
			p.progress(p.done, total)
		}
	}
	return n, err
}
