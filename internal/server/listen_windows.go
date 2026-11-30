package server

import "syscall"

// portBlocked: WSAEADDRINUSE when another program listens on the port, and
// WSAEACCES when one holds it exclusively (Apache and IIS do, as do many
// Windows services) or Windows reserved it for Hyper-V, WSL or Docker (see
// netsh int ipv4 show excludedportrange protocol=tcp).
func portBlocked(errno syscall.Errno) bool {
	const wsaeacces, wsaeaddrinuse = 10013, 10048
	return errno == wsaeacces || errno == wsaeaddrinuse
}
