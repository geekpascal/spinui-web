package server

import (
	"errors"
	"net"
	"syscall"
)

// PortUnavailable reports whether err means the port could not be opened
// because another program holds it or the system reserved it, as opposed to
// any other failure to listen.
func PortUnavailable(err error) bool {
	var errno syscall.Errno
	return errors.As(err, &errno) && portBlocked(errno)
}

// listenWithFallback opens port. When that is only unavailable it opens the
// first of others that is ("0" asks the OS for any free port); if none is,
// the error is port's own.
func listenWithFallback(host, port string, others []string) ([]net.Listener, error) {
	listeners, err := listenLoopback(host, port)
	if err == nil || !PortUnavailable(err) {
		return listeners, err
	}
	for _, p := range others {
		if p == "" || p == port {
			continue
		}
		if ls, otherErr := listenLoopback(host, p); otherErr == nil {
			return ls, nil
		}
	}
	return nil, err
}
