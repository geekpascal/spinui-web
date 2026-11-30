//go:build !windows

package server

import "syscall"

// portBlocked: EADDRINUSE when another program listens on the port, EACCES
// when the system keeps it (ports below 1024 without privileges).
func portBlocked(errno syscall.Errno) bool {
	return errno == syscall.EADDRINUSE || errno == syscall.EACCES
}
