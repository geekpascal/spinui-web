package cli

import (
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeIDE answers /api/health as SpinUI does, on ln.
func fakeIDE(t *testing.T, ln net.Listener) {
	t.Helper()
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/health" {
			w.Write([]byte(`{"app":"spinui"}`))
			return
		}
		http.NotFound(w, r)
	})}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
}

// freePort is a port nothing listens on, for the IDE to start on.
func freePort(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strings.TrimPrefix(ln.Addr().String(), "127.0.0.1:")
	ln.Close()
	return port
}

func useStarter(t *testing.T, start func() (<-chan struct{}, error)) *int {
	t.Helper()
	calls := 0
	old, oldTimeout := startIDEProcess, ideStartTimeout
	startIDEProcess = func() (<-chan struct{}, error) { calls++; return start() }
	ideStartTimeout = 3 * time.Second
	t.Cleanup(func() { startIDEProcess, ideStartTimeout = old, oldTimeout })
	return &calls
}

func TestEnsureIDEUsesTheRunningOne(t *testing.T) {
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	fakeIDE(t, ln)
	t.Setenv("PORT", strings.TrimPrefix(ln.Addr().String(), "127.0.0.1:"))
	calls := useStarter(t, func() (<-chan struct{}, error) { return nil, errors.New("should not start") })

	base, started, err := ensureIDE()
	if err != nil || started || *calls != 0 {
		t.Fatalf("ensureIDE() = %q, %v, %v after %d starts; want the running IDE", base, started, err, *calls)
	}
}

// With no IDE running, /open starts one and waits for it to answer.
func TestEnsureIDEStartsOneAndWaits(t *testing.T) {
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	port := freePort(t)
	t.Setenv("PORT", port)
	calls := useStarter(t, func() (<-chan struct{}, error) {
		// Like the real server, it takes a moment before it answers.
		go func() {
			time.Sleep(300 * time.Millisecond)
			ln, err := net.Listen("tcp", "127.0.0.1:"+port)
			if err != nil {
				t.Error(err)
				return
			}
			fakeIDE(t, ln)
		}()
		return make(chan struct{}), nil
	})

	base, started, err := ensureIDE()
	if err != nil || !started || base != "http://127.0.0.1:"+port || *calls != 1 {
		t.Fatalf("ensureIDE() = %q, %v, %v after %d starts; want a started IDE on %s", base, started, err, *calls, port)
	}
}

// An IDE that moves off a taken default port is found where it notes it went.
func TestEnsureIDEFindsTheMovedPort(t *testing.T) {
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	t.Setenv("PORT", freePort(t))
	useStarter(t, func() (<-chan struct{}, error) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return nil, err
		}
		fakeIDE(t, ln)
		rememberPort(strings.TrimPrefix(ln.Addr().String(), "127.0.0.1:"))
		return make(chan struct{}), nil
	})

	if _, started, err := ensureIDE(); err != nil || !started {
		t.Fatalf("ensureIDE() = %v, %v; want the IDE on its new port", started, err)
	}
}

// An IDE that stops while starting is reported with the last line it wrote.
func TestEnsureIDEReportsAFailedStart(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SPINUI_CONFIG_DIR", dir)
	t.Setenv("PORT", freePort(t))
	useStarter(t, func() (<-chan struct{}, error) {
		os.WriteFile(filepath.Join(dir, ideLogFile), []byte("SpinUI starting\n✗ the database is locked\n"), 0o600)
		exited := make(chan struct{})
		close(exited)
		return exited, nil
	})

	_, _, err := ensureIDE()
	if err == nil || !strings.Contains(err.Error(), "stopped while starting: ✗ the database is locked") {
		t.Fatalf("err = %v; want the stop and the log's last line", err)
	}
}

func TestEnsureIDEGivesUpAfterTheTimeout(t *testing.T) {
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	t.Setenv("PORT", freePort(t))
	useStarter(t, func() (<-chan struct{}, error) { return make(chan struct{}), nil })
	ideStartTimeout = 500 * time.Millisecond

	_, _, err := ensureIDE()
	if err == nil || !strings.Contains(err.Error(), "did not start within 500ms") {
		t.Fatalf("err = %v; want a timeout", err)
	}
}
