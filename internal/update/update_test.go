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
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// releaseArchive builds a release archive whose spinui is a script that
// reports the given version.
func releaseArchive(t *testing.T, version string) []byte {
	t.Helper()
	script := []byte("#!/bin/sh\necho spinui " + version + "\n")
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range map[string][]byte{"spinui": script, "README.md": []byte("readme")} {
		_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
		_, _ = tw.Write(body)
	}
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

type fakeGitHub struct {
	srv        *httptest.Server
	apiCalls   atomic.Int32
	pageCalls  atomic.Int32
	apiLimited atomic.Bool // the API answers with GitHub's rate limit
	apiDown    atomic.Bool // the API answers 500
	pageDown   atomic.Bool // the website answers 500
	tag        string
	archive    []byte
	sums       string
}

func newFakeGitHub(t *testing.T, tag string) *fakeGitHub {
	t.Helper()
	f := &fakeGitHub{tag: tag, archive: releaseArchive(t, tag)}
	sum := sha256.Sum256(f.archive)
	f.sums = hex.EncodeToString(sum[:]) + "  " + AssetName() + "\n"
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		files := "/" + Repo + "/releases/download/" + f.tag + "/"
		switch r.URL.Path {
		case "/" + Repo + "/releases/latest":
			f.pageCalls.Add(1)
			if f.pageDown.Load() {
				http.Error(w, "unavailable", http.StatusInternalServerError)
				return
			}
			http.Redirect(w, r, f.srv.URL+"/"+Repo+"/releases/tag/"+f.tag, http.StatusFound)
		case files + AssetName():
			_, _ = w.Write(f.archive)
		case files + "checksums.txt":
			fmt.Fprint(w, f.sums)
		case "/repos/" + Repo + "/releases/latest":
			f.apiCalls.Add(1)
			if f.apiLimited.Load() {
				w.Header().Set("X-RateLimit-Remaining", "0")
				w.Header().Set("X-RateLimit-Reset", fmt.Sprint(time.Now().Add(10*time.Minute).Unix()))
				http.Error(w, `{"message":"API rate limit exceeded"}`, http.StatusForbidden)
				return
			}
			if f.apiDown.Load() {
				http.Error(w, "unavailable", http.StatusInternalServerError)
				return
			}
			if ua := r.Header.Get("User-Agent"); !strings.HasPrefix(ua, "spinui/") {
				t.Errorf("User-Agent = %q", ua)
			}
			_ = json.NewEncoder(w).Encode(Release{Tag: f.tag, URL: "https://example.invalid/notes", Assets: []Asset{
				{Name: AssetName(), URL: f.srv.URL + "/dl/" + AssetName()},
				{Name: "checksums.txt", URL: f.srv.URL + "/dl/checksums.txt"},
			}})
		case "/dl/" + AssetName():
			_, _ = w.Write(f.archive)
		case "/dl/checksums.txt":
			fmt.Fprint(w, f.sums)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.srv.Close)
	oldAPI, oldWeb := apiBase, webBase
	apiBase, webBase = f.srv.URL, f.srv.URL
	t.Cleanup(func() { apiBase, webBase = oldAPI, oldWeb })
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	t.Setenv("SPINUI_NO_UPDATE_CHECK", "")
	return f
}

func TestVersions(t *testing.T) {
	for _, c := range []struct {
		a, b  string
		newer bool
	}{
		{"v0.2.0", "v0.1.0", true},
		{"v0.10.0", "v0.9.9", true},
		{"v1.0.0", "v1.0.0", false},
		{"v0.1.0", "v0.2.0", false},
		{"v0.2.0", "5ca97f4", true}, // a release beats a source build
		{"5ca97f4", "v0.1.0", false},
		// Source builds count as the release they're built on, plus commits.
		{"v0.2.0", "v0.2.0-3-g4e73d54", false},
		{"v0.2.1", "v0.2.0-3-g4e73d54", true},
		{"v0.2.0", "v0.2.0-dirty", false},
		{"v0.2.1", "v0.2.1-1-g1997cec-dirty", false},
		{"v0.3.0", "dev", true},
	} {
		if got := Newer(c.a, c.b); got != c.newer {
			t.Errorf("Newer(%s, %s) = %v", c.a, c.b, got)
		}
	}
	for v, want := range map[string]bool{"v0.1.0": true, "5ca97f4": false, "v0.1.0-3-gabc123": false, "dev": false, "v0.1.0-dirty": false} {
		if IsRelease(v) != want {
			t.Errorf("IsRelease(%q) != %v", v, want)
		}
	}
}

func TestCheckAsksGitHubAgainAfterAnHour(t *testing.T) {
	f := newFakeGitHub(t, "v0.2.0")
	ctx := context.Background()

	st, err := Check(ctx, "v0.1.0", false)
	if err != nil || !st.Available || !st.Notify || st.Latest != "v0.2.0" || st.URL == "" {
		t.Fatalf("status = %+v, err = %v", st, err)
	}
	if _, err := Check(ctx, "v0.1.0", false); err != nil || f.apiCalls.Load() != 1 {
		t.Fatalf("second check right away should use the saved answer (API calls: %d)", f.apiCalls.Load())
	}
	if _, err := Check(ctx, "v0.1.0", true); err != nil || f.apiCalls.Load() != 2 {
		t.Fatalf("forced check should ask GitHub (API calls: %d)", f.apiCalls.Load())
	}

	// A release published since the last ask is seen within the hour: a saved
	// answer 40 minutes old is still used, one an hour old is not, so each
	// hourly look in a running spinui or IDE asks.
	saved, _ := readCache()
	saved.CheckedAt = time.Now().Add(-40 * time.Minute)
	writeCache(saved)
	if _, err := Check(ctx, "v0.1.0", false); err != nil || f.apiCalls.Load() != 2 {
		t.Fatalf("a 40-minute-old answer should be used (API calls: %d)", f.apiCalls.Load())
	}
	saved.CheckedAt = time.Now().Add(-time.Hour)
	writeCache(saved)
	if _, err := Check(ctx, "v0.1.0", false); err != nil || f.apiCalls.Load() != 3 {
		t.Fatalf("an hour-old answer should make it ask GitHub again (API calls: %d)", f.apiCalls.Load())
	}

	// Up to date, and a source build: no unprompted notice.
	if st, _ := Check(ctx, "v0.2.0", false); st.Available || st.Notify {
		t.Fatalf("up to date: %+v", st)
	}
	if st, _ := Check(ctx, "5ca97f4", false); !st.Available || st.Notify {
		t.Fatalf("source build should be offered the release but not nagged: %+v", st)
	}
}

func TestCheckOffNeverContactsGitHub(t *testing.T) {
	f := newFakeGitHub(t, "v0.2.0")
	t.Setenv("SPINUI_NO_UPDATE_CHECK", "1")
	st, err := Check(context.Background(), "v0.1.0", false)
	if err != nil || st.Enabled || st.Notify || f.apiCalls.Load() != 0 {
		t.Fatalf("status = %+v, err = %v, API calls = %d", st, err, f.apiCalls.Load())
	}
	// `spinui update` (force) still works.
	if st, _ := Check(context.Background(), "v0.1.0", true); !st.Available || st.Notify {
		t.Fatalf("forced check with notices off: %+v", st)
	}
}

func installFixture(t *testing.T) (string, Release) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("install is not supported on Windows")
	}
	rel, err := Latest(context.Background(), "v0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "spinui")
	if err := os.WriteFile(target, []byte("old binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	return target, rel
}

func TestInstallReplacesTheBinary(t *testing.T) {
	newFakeGitHub(t, "v0.2.0")
	target, rel := installFixture(t)
	version, err := Install(context.Background(), rel, target, "v0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if version != "v0.2.0" {
		t.Fatalf("version = %q", version)
	}
	data, _ := os.ReadFile(target)
	if !strings.Contains(string(data), "echo spinui v0.2.0") {
		t.Fatalf("target not replaced: %q", data)
	}
	if entries, _ := os.ReadDir(filepath.Dir(target)); len(entries) != 1 {
		t.Fatalf("temporary files left behind: %v", entries)
	}
}

func TestInstallRefusesATamperedDownload(t *testing.T) {
	f := newFakeGitHub(t, "v0.2.0")
	target, rel := installFixture(t)
	f.archive = append(f.archive, 'x')
	_, err := Install(context.Background(), rel, target, "v0.1.0")
	if err == nil || !strings.Contains(err.Error(), "does not match the SHA-256") {
		t.Fatalf("err = %v", err)
	}
	if data, _ := os.ReadFile(target); string(data) != "old binary" {
		t.Fatalf("target changed after a failed install: %q", data)
	}
}

func TestInstallExplainsAnUnwritableFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	newFakeGitHub(t, "v0.2.0")
	target, rel := installFixture(t)
	dir := filepath.Dir(target)
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	_, err := Install(context.Background(), rel, target, "v0.1.0")
	if err == nil || !strings.Contains(err.Error(), "can't write to") {
		t.Fatalf("err = %v", err)
	}
}

func TestInstallNeedsChecksums(t *testing.T) {
	newFakeGitHub(t, "v0.2.0")
	target, rel := installFixture(t)
	rel.Assets = rel.Assets[:1] // archive only
	if _, err := Install(context.Background(), rel, target, "v0.1.0"); err == nil || !strings.Contains(err.Error(), "can't be verified") {
		t.Fatalf("err = %v", err)
	}
}

func zipArchive(t *testing.T, version string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.CreateHeader(&zip.FileHeader{Name: "spinui.exe", Method: zip.Deflate})
	_, _ = w.Write([]byte("#!/bin/sh\necho spinui " + version + "\n"))
	r, _ := zw.Create("README.md")
	_, _ = r.Write([]byte("readme"))
	_ = zw.Close()
	return buf.Bytes()
}

// The Windows path, exercised here with a script standing in for spinui.exe:
// the running binary is moved aside rather than overwritten, and the next
// start deletes it.
func TestWindowsInstallMovesTheRunningBinaryAside(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("covered by the real Windows check in CI")
	}
	archive := zipArchive(t, "v0.3.0")
	sum := sha256.Sum256(archive)
	name := assetName("windows", runtime.GOARCH)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + name:
			_, _ = w.Write(archive)
		case "/checksums.txt":
			fmt.Fprintf(w, "%s  %s\n", hex.EncodeToString(sum[:]), name)
		}
	}))
	t.Cleanup(srv.Close)
	rel := Release{Tag: "v0.3.0", Assets: []Asset{{Name: name, URL: srv.URL + "/" + name}, {Name: "checksums.txt", URL: srv.URL + "/checksums.txt"}}}

	dir := t.TempDir()
	target := filepath.Join(dir, "spinui.exe")
	if err := os.WriteFile(target, []byte("old binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	version, err := install(context.Background(), rel, target, "v0.2.0", "windows", nil)
	if err != nil || version != "v0.3.0" {
		t.Fatalf("install = %q, %v", version, err)
	}
	if data, _ := os.ReadFile(target); !strings.Contains(string(data), "echo spinui v0.3.0") {
		t.Fatalf("target not replaced: %q", data)
	}
	old, _ := filepath.Glob(target + ".old-*")
	if len(old) != 1 {
		t.Fatalf("old binary should be moved aside once, found %v", old)
	}
	if data, _ := os.ReadFile(old[0]); string(data) != "old binary" {
		t.Fatalf("moved-aside file = %q", data)
	}
	cleanupOld(target)
	if left, _ := filepath.Glob(target + ".old-*"); len(left) != 0 {
		t.Fatalf("cleanup left %v", left)
	}
	if assetName("windows", "arm64") != "spinui_windows_arm64.zip" || assetName("linux", "amd64") != "spinui_linux_amd64.tar.gz" {
		t.Fatal("asset names changed")
	}
}

// The downgrade a user hit: a build three commits after v0.2.0 was offered
// the v0.2.0 release as an update.
func TestSourceBuildIsNotOfferedAnOlderRelease(t *testing.T) {
	newFakeGitHub(t, "v0.2.0")
	st, err := Check(context.Background(), "v0.2.0-3-g4e73d54", true)
	if err != nil {
		t.Fatal(err)
	}
	if st.Available || st.Notify {
		t.Fatalf("v0.2.0 offered to a newer build: %+v", st)
	}
	if !AheadOf("v0.2.0-3-g4e73d54", "v0.2.0") || AheadOf("v0.2.0", "v0.2.0") || AheadOf("dev", "v0.2.0") {
		t.Fatal("AheadOf misjudged")
	}
	if st, _ := Check(context.Background(), "v0.1.9-7-gabc1234", true); !st.Available {
		t.Fatalf("an older source build should be offered v0.2.0: %+v", st)
	}
}

func TestInstalledUpdateNoticesAReplacedBinary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as the binary")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "spinui")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho spinui v0.2.0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	startup.Lock()
	startup.path, startup.modTime, startup.size, startup.checkedMod, startup.version = "", time.Time{}, 0, time.Time{}, ""
	startup.Unlock()
	info, _ := os.Stat(bin)
	startup.Lock()
	startup.path, startup.modTime, startup.size = bin, info.ModTime(), info.Size()
	startup.Unlock()
	t.Cleanup(func() {
		startup.Lock()
		startup.path = ""
		startup.Unlock()
	})

	if v, ok := InstalledUpdate(); ok {
		t.Fatalf("unchanged binary reported as updated: %q", v)
	}
	// An update replaces the file (rename, so a new modification time).
	newBin := filepath.Join(dir, ".new")
	_ = os.WriteFile(newBin, []byte("#!/bin/sh\necho spinui v0.2.1\n"), 0o755)
	later := info.ModTime().Add(2 * time.Second)
	_ = os.Chtimes(newBin, later, later)
	if err := os.Rename(newBin, bin); err != nil {
		t.Fatal(err)
	}
	if v, ok := InstalledUpdate(); !ok || v != "v0.2.1" {
		t.Fatalf("InstalledUpdate = %q, %v", v, ok)
	}
}

// A slow download finishes (there is no limit on the whole download), and
// progress is reported; a download that stops sending data is given up.
func TestDownloadsOnlyFailWhenTheyStall(t *testing.T) {
	old := stallTimeout
	stallTimeout = 300 * time.Millisecond
	t.Cleanup(func() { stallTimeout = old })

	payload := make([]byte, 64<<10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
		flusher := w.(http.Flusher)
		for off := 0; off < len(payload); off += 8 << 10 {
			_, _ = w.Write(payload[off : off+8<<10])
			flusher.Flush()
			if r.URL.Path == "/stall" && off >= 16<<10 {
				time.Sleep(2 * time.Second) // stops sending mid-way
				return
			}
			time.Sleep(100 * time.Millisecond) // slow but steady: 0.8s in all, longer than the stall limit
		}
	}))
	t.Cleanup(srv.Close)

	var calls int
	var lastDone, lastTotal int64
	data, err := downloadWith(context.Background(), srv.URL+"/slow", "test", func(done, total int64) {
		calls, lastDone, lastTotal = calls+1, done, total
	})
	if err != nil || len(data) != len(payload) {
		t.Fatalf("slow download: %d bytes, %v", len(data), err)
	}
	if calls < 2 || lastDone != int64(len(payload)) || lastTotal != int64(len(payload)) {
		t.Fatalf("progress: %d calls, last %d/%d", calls, lastDone, lastTotal)
	}

	if _, err := downloadWith(context.Background(), srv.URL+"/stall", "test", nil); err == nil || !strings.Contains(err.Error(), "stalled") {
		t.Fatalf("stalled download: err = %v", err)
	}
}

func TestARateLimitedAPIFallsBackToTheReleasePage(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install is not supported on Windows")
	}
	f := newFakeGitHub(t, "v0.2.0")
	f.apiLimited.Store(true)

	st, err := Check(context.Background(), "v0.1.0", true)
	if err != nil || !st.Available || st.Latest != "v0.2.0" || !strings.HasSuffix(st.URL, "/releases/tag/v0.2.0") {
		t.Fatalf("status = %+v, err = %v", st, err)
	}
	if f.apiCalls.Load() != 1 || f.pageCalls.Load() != 1 {
		t.Errorf("API calls %d, page calls %d; want one of each", f.apiCalls.Load(), f.pageCalls.Load())
	}

	// The release it built from the page installs, checksum and all.
	rel, err := Latest(context.Background(), "v0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "spinui")
	if err := os.WriteFile(target, []byte("old binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := Install(context.Background(), rel, target, "v0.1.0"); err != nil || got != "v0.2.0" {
		t.Fatalf("Install = %q, %v", got, err)
	}
}

func TestAnyAPIFailureTriesTheReleasePage(t *testing.T) {
	f := newFakeGitHub(t, "v0.3.1")
	f.apiDown.Store(true)
	if rel, err := Latest(context.Background(), "v0.1.0"); err != nil || rel.Tag != "v0.3.1" {
		t.Fatalf("Latest = %+v, %v", rel, err)
	}
}

func TestWhenBothRefuseTheErrorSaysWhy(t *testing.T) {
	f := newFakeGitHub(t, "v0.2.0")
	f.pageDown.Store(true)

	f.apiLimited.Store(true)
	_, err := Check(context.Background(), "v0.1.0", true)
	if err == nil || !strings.Contains(err.Error(), "GitHub is limiting requests from this network until ") ||
		!strings.Contains(err.Error(), "couldn't be reached either: ") || strings.Contains(err.Error(), `Get "`) {
		t.Fatalf("rate limited: %v", err)
	}

	f.apiLimited.Store(false)
	f.apiDown.Store(true)
	_, err = Check(context.Background(), "v0.1.0", true)
	if err == nil || !strings.Contains(err.Error(), "could not check for updates") || !strings.Contains(err.Error(), "HTTP 500") {
		t.Fatalf("API down: %v", err)
	}
}

func TestCheckingThenInstallingAsksGitHubOnce(t *testing.T) {
	f := newFakeGitHub(t, "v0.2.0")
	if _, err := Check(context.Background(), "v0.1.0", true); err != nil {
		t.Fatal(err)
	}
	if _, err := Latest(context.Background(), "v0.1.0"); err != nil {
		t.Fatal(err)
	}
	if n := f.apiCalls.Load(); n != 1 {
		t.Errorf("a check then an install asked GitHub %d times", n)
	}
	// A forced check still asks.
	if _, err := Check(context.Background(), "v0.1.0", true); err != nil || f.apiCalls.Load() != 2 {
		t.Errorf("a forced check didn't ask GitHub (calls: %d, err: %v)", f.apiCalls.Load(), err)
	}
}
