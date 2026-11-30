package server

import (
	"fmt"
	"net"
	"testing"
)

// takenPort holds a loopback port for the rest of the test.
func takenPort(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	return fmt.Sprint(ln.Addr().(*net.TCPAddr).Port)
}

// freePort is a loopback port nothing was listening on a moment ago.
func freePort(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return fmt.Sprint(ln.Addr().(*net.TCPAddr).Port)
}

func portOf(t *testing.T, listeners []net.Listener) string {
	t.Helper()
	t.Cleanup(func() {
		for _, ln := range listeners {
			ln.Close()
		}
	})
	return fmt.Sprint(listeners[0].Addr().(*net.TCPAddr).Port)
}

func TestListenReportsATakenPortAsUnavailable(t *testing.T) {
	taken := takenPort(t)
	_, err := listenWithFallback("127.0.0.1", taken, nil)
	if err == nil {
		t.Fatal("listened on a port another listener holds")
	}
	if !PortUnavailable(err) {
		t.Fatalf("PortUnavailable(%v) = false", err)
	}
}

func TestListenMovesOffATakenPort(t *testing.T) {
	taken := takenPort(t)
	listeners, err := listenWithFallback("127.0.0.1", taken, []string{"0"})
	if err != nil {
		t.Fatal(err)
	}
	if got := portOf(t, listeners); got == taken {
		t.Fatalf("still on taken port %s", got)
	}
}

func TestListenTriesThePreferredPortFirst(t *testing.T) {
	taken, preferred := takenPort(t), freePort(t)
	listeners, err := listenWithFallback("127.0.0.1", taken, []string{preferred, "0"})
	if err != nil {
		t.Fatal(err)
	}
	if got := portOf(t, listeners); got != preferred {
		t.Fatalf("moved to %s, want the preferred %s", got, preferred)
	}
}

func TestListenSkipsATakenPreferredPort(t *testing.T) {
	taken, alsoTaken := takenPort(t), takenPort(t)
	listeners, err := listenWithFallback("127.0.0.1", taken, []string{alsoTaken, "0"})
	if err != nil {
		t.Fatal(err)
	}
	if got := portOf(t, listeners); got == taken || got == alsoTaken {
		t.Fatalf("moved to taken port %s", got)
	}
}

func TestListenUsesAFreePortAsAsked(t *testing.T) {
	want := freePort(t)
	listeners, err := listenWithFallback("127.0.0.1", want, []string{"0"})
	if err != nil {
		t.Fatal(err)
	}
	if got := portOf(t, listeners); got != want {
		t.Fatalf("listened on %s, want %s", got, want)
	}
}

func TestListenDoesNotMoveOnOtherErrors(t *testing.T) {
	_, err := listenWithFallback("127.0.0.1", "not-a-port", []string{"0"})
	if err == nil {
		t.Fatal("want an error for a malformed port")
	}
	if PortUnavailable(err) {
		t.Fatalf("PortUnavailable(%v) = true for a malformed port", err)
	}
}
