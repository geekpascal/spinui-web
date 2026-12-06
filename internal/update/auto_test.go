package update

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// autoFixture is a fake GitHub with release tag and an installed spinui,
// with nothing remembered from other tests.
func autoFixture(t *testing.T, tag string) (*fakeGitHub, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("install is not supported on Windows")
	}
	f := newFakeGitHub(t, tag)
	t.Setenv("SPINUI_NO_AUTO_UPDATE", "")
	autoFailed.Range(func(k, _ any) bool { autoFailed.Delete(k); return true })
	target := filepath.Join(t.TempDir(), "spinui")
	if err := os.WriteFile(target, []byte("old binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	return f, target
}

func binary(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestAutoInstallInstallsANewerRelease(t *testing.T) {
	_, target := autoFixture(t, "v0.2.0")
	got, err := AutoInstall(context.Background(), "v0.1.0", target)
	if err != nil || got != "v0.2.0" {
		t.Fatalf("AutoInstall = %q, %v; want v0.2.0 installed", got, err)
	}
	if !strings.Contains(binary(t, target), "echo spinui v0.2.0") {
		t.Fatal("the binary was not replaced")
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("SPINUI_CONFIG_DIR"), "update.lock")); !os.IsNotExist(err) {
		t.Errorf("the install lock was left behind: %v", err)
	}
}

func TestAutoInstallLeavesAloneWhatItShould(t *testing.T) {
	for _, tc := range []struct {
		name, current, env, value string
	}{
		{"a source build", "v0.1.0-3-gabc1234", "", ""},
		{"auto-update turned off", "v0.1.0", "SPINUI_NO_AUTO_UPDATE", "1"},
		{"checks turned off", "v0.1.0", "SPINUI_NO_UPDATE_CHECK", "1"},
		{"the latest release", "v0.2.0", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, target := autoFixture(t, "v0.2.0")
			if tc.env != "" {
				t.Setenv(tc.env, tc.value)
			}
			got, err := AutoInstall(context.Background(), tc.current, target)
			if err != nil || got != "" || binary(t, target) != "old binary" {
				t.Fatalf("AutoInstall = %q, %v; want nothing installed", got, err)
			}
			if tc.current != "v0.2.0" && f.apiCalls.Load()+f.pageCalls.Load() != 0 {
				t.Errorf("asked GitHub %d times; want none", f.apiCalls.Load()+f.pageCalls.Load())
			}
		})
	}
}

// Every terminal UI and the IDE look for updates; only one installs.
func TestAutoInstallWaitsForAnotherInstall(t *testing.T) {
	_, target := autoFixture(t, "v0.2.0")
	lock := filepath.Join(os.Getenv("SPINUI_CONFIG_DIR"), "update.lock")
	if err := os.WriteFile(lock, []byte("12345\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := AutoInstall(context.Background(), "v0.1.0", target); err != nil || got != "" || binary(t, target) != "old binary" {
		t.Fatalf("AutoInstall = %q, %v while another spinui installs; want it to leave the install to that one", got, err)
	}

	// A lock left by a spinui that stopped mid-install doesn't block forever.
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(lock, old, old); err != nil {
		t.Fatal(err)
	}
	if got, err := AutoInstall(context.Background(), "v0.1.0", target); err != nil || got != "v0.2.0" {
		t.Fatalf("AutoInstall = %q, %v past a stale lock; want v0.2.0", got, err)
	}
}

// A release another spinui already installed is reported, not downloaded.
func TestAutoInstallReportsAnInstalledUpdate(t *testing.T) {
	_, target := autoFixture(t, "v0.2.0")
	running := filepath.Join(t.TempDir(), "spinui")
	os.WriteFile(running, []byte("#!/bin/sh\necho spinui v0.1.0\n"), 0o755)
	info, _ := os.Stat(running)
	startup.Lock()
	startup.path, startup.modTime, startup.size, startup.checkedMod, startup.version = running, info.ModTime(), info.Size(), time.Time{}, ""
	startup.Unlock()
	t.Cleanup(func() {
		startup.Lock()
		startup.path = ""
		startup.Unlock()
	})
	later := info.ModTime().Add(2 * time.Second)
	os.WriteFile(running, []byte("#!/bin/sh\necho spinui v0.2.0\n"), 0o755)
	os.Chtimes(running, later, later)

	got, err := AutoInstall(context.Background(), "v0.1.0", target)
	if err != nil || got != "v0.2.0" {
		t.Fatalf("AutoInstall = %q, %v; want the v0.2.0 already on disk", got, err)
	}
	if binary(t, target) != "old binary" {
		t.Error("downloaded a release that was already installed")
	}
}

// A folder it can't write to fails once; the next look doesn't download again.
func TestAutoInstallGivesUpOnAReleaseItCouldNotInstall(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can write anywhere")
	}
	f, target := autoFixture(t, "v0.2.0")
	dir := filepath.Dir(target)
	os.Chmod(dir, 0o555)
	t.Cleanup(func() { os.Chmod(dir, 0o755) })

	if _, err := AutoInstall(context.Background(), "v0.1.0", target); err == nil || !strings.Contains(err.Error(), "installing v0.2.0") {
		t.Fatalf("err = %v; want the failed install", err)
	}
	calls := f.apiCalls.Load() + f.pageCalls.Load()
	if got, err := AutoInstall(context.Background(), "v0.1.0", target); err != nil || got != "" {
		t.Fatalf("second AutoInstall = %q, %v; want it to leave the failed release alone", got, err)
	}
	if n := f.apiCalls.Load() + f.pageCalls.Load(); n != calls {
		t.Errorf("asked GitHub again (%d → %d)", calls, n)
	}
}
