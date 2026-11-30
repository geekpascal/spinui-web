package server

import (
	"net"
	"os"
	"syscall"
	"testing"
)

// A port Windows reserved, or that another program holds exclusively (as
// Apache does), fails with WSAEACCES rather than WSAEADDRINUSE:
// "bind: An attempt was made to access a socket in a way forbidden by its
// access permissions."
func TestListenTreatsAReservedPortAsUnavailable(t *testing.T) {
	err := &net.OpError{Op: "listen", Net: "tcp", Err: os.NewSyscallError("bind", syscall.Errno(10013))}
	if !PortUnavailable(err) {
		t.Fatalf("PortUnavailable(%v) = false", err)
	}
}
