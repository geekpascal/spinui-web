package server

import (
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// listeningPort is a TCP port a process started from inside SpinUI is
// listening on.
type listeningPort struct {
	Port    int    `json:"port"`
	PID     int    `json:"pid"`
	Process string `json:"process"`
}

// procInfo is one row of the machine's process table.
type procInfo struct {
	PID  int
	PPID int
	Name string
}

// ancestryDepthLimit stops the walk from spinning if the process table is
// inconsistent between the two snapshots we take (a pid can be its own
// ancestor once pids are reused mid-scan).
const ancestryDepthLimit = 64

// Ports below minDetectedPort are system services. User-space listeners go all
// the way to 65535 — including the ephemeral ports SpinUI assigns with
// Listen(":0") for live preview.
const (
	minDetectedPort = 1024
	maxDetectedPort = 65535
)

var (
	detectedPortsMu   sync.Mutex
	detectedPortsAt   time.Time
	detectedPortsLast []listeningPort

	// ownedPIDs remembers processes already shown to descend from SpinUI.
	//
	// A server launched from the terminal is a grandchild via a shell, and that
	// shell usually exits straight after. Once it does, the live process table
	// no longer connects the server back to us, so ancestry alone would make
	// the port vanish. Descendants are recorded while the chain is still
	// intact, and forgotten once the process itself is gone.
	ownedPIDs = map[int]bool{}
)

// detectListeningPorts lists local TCP listeners belonging to SpinUI and to
// anything started from inside it.
//
// The Ports panel is scoped to this app on purpose. A desktop runs a dozen
// background services — a database, Apache, an FTP daemon, a design tool's
// helper — and listing those would put the same irrelevant rows in front of
// the user in every project, with no way to act on any of them.
//
// The panel polls every couple of seconds while it is open, so results are
// cached briefly; each poll would otherwise spawn a process or two.
func detectListeningPorts() []listeningPort {
	detectedPortsMu.Lock()
	defer detectedPortsMu.Unlock()

	if time.Since(detectedPortsAt) < time.Second && detectedPortsAt != (time.Time{}) {
		return detectedPortsLast
	}

	var ports []listeningPort
	if runtime.GOOS == "windows" {
		ports = detectWindowsListeningPorts()
	} else {
		ports = detectUnixListeningPorts()
	}
	ports = keepOwnedPorts(ports, processTree(), os.Getpid())

	sort.Slice(ports, func(i, j int) bool { return ports[i].Port < ports[j].Port })
	detectedPortsLast = ports
	detectedPortsAt = time.Now()
	return ports
}

// keepOwnedPorts drops listeners that do not descend from self, and fills in
// any process name the listener scan could not resolve.
//
// An unreadable process table means we cannot tell our own servers from the
// machine's, so nothing is reported rather than everything.
func keepOwnedPorts(ports []listeningPort, tree map[int]procInfo, self int) []listeningPort {
	if len(tree) == 0 {
		return nil
	}
	pruneOwnedPIDs(tree)

	kept := make([]listeningPort, 0, len(ports))
	for _, entry := range ports {
		if !isOwnedPID(tree, self, entry.PID) {
			continue
		}
		if entry.Process == "" {
			entry.Process = tree[entry.PID].Name
		}
		kept = append(kept, entry)
	}
	return kept
}

// isOwnedPID reports whether pid is self or descends from it, remembering the
// whole chain so a later scan still recognises it after the parents exit.
func isOwnedPID(tree map[int]procInfo, self, pid int) bool {
	if pid <= 0 {
		return false
	}

	chain := make([]int, 0, 8)
	for depth := 0; depth < ancestryDepthLimit; depth++ {
		if pid == self || ownedPIDs[pid] {
			for _, seen := range chain {
				ownedPIDs[seen] = true
			}
			ownedPIDs[pid] = true
			return true
		}
		proc, ok := tree[pid]
		if !ok || proc.PPID <= 0 || proc.PPID == pid {
			return false
		}
		chain = append(chain, pid)
		pid = proc.PPID
	}
	return false
}

// pruneOwnedPIDs forgets processes that have exited, so the memo cannot
// mistake a recycled pid for a server we started.
func pruneOwnedPIDs(tree map[int]procInfo) {
	for pid := range ownedPIDs {
		if _, alive := tree[pid]; !alive {
			delete(ownedPIDs, pid)
		}
	}
}

// detectWindowsListeningPorts reports listeners with their pid only; names are
// filled in from the process table during the ownership pass, which has to run
// anyway.
// invalidateDetectedPorts drops the cached scan so the next call re-reads the
// machine. Used after we stop a process, whose port would otherwise linger in
// the panel until the cache expired.
func invalidateDetectedPorts() {
	detectedPortsMu.Lock()
	defer detectedPortsMu.Unlock()
	detectedPortsAt = time.Time{}
	detectedPortsLast = nil
}

// pidHoldingPort returns the pid listening on port, or 0 if none. Used after
// a stop so we can kill a child that outlived its shell wrapper.
func pidHoldingPort(port int) int {
	if port <= 0 {
		return 0
	}
	var ports []listeningPort
	if runtime.GOOS == "windows" {
		ports = detectWindowsListeningPorts()
	} else {
		ports = detectUnixListeningPorts()
	}
	for _, found := range ports {
		if found.Port == port {
			return found.PID
		}
	}
	return 0
}

func detectWindowsListeningPorts() []listeningPort {
	out, err := exec.Command("netstat", "-ano", "-p", "TCP").Output()
	if err != nil {
		return nil
	}
	return parseNetstatListening(string(out))
}

// parseNetstatListening reads `netstat -ano -p TCP` rows:
//
//	TCP    127.0.0.1:5000    0.0.0.0:0    LISTENING    12345
func parseNetstatListening(out string) []listeningPort {
	seen := make(map[int]bool)
	var ports []listeningPort

	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || !strings.EqualFold(fields[0], "TCP") {
			continue
		}
		if !strings.EqualFold(fields[3], "LISTENING") {
			continue
		}
		port, ok := portFromAddress(fields[1])
		if !ok || seen[port] {
			continue
		}
		pid, err := strconv.Atoi(fields[4])
		if err != nil {
			continue
		}
		seen[port] = true
		ports = append(ports, listeningPort{Port: port, PID: pid})
	}
	return ports
}

func detectUnixListeningPorts() []listeningPort {
	if out, err := exec.Command("lsof", "-nP", "-iTCP", "-sTCP:LISTEN").Output(); err == nil {
		if ports := parseLsofListening(string(out)); len(ports) > 0 {
			return ports
		}
	}
	if out, err := exec.Command("ss", "-ltnp").Output(); err == nil {
		return parseSSListening(string(out))
	}
	return nil
}

// parseLsofListening reads `lsof -nP -iTCP -sTCP:LISTEN` rows:
//
//	python  12345 me  3u  IPv4 0x1  0t0  TCP 127.0.0.1:5000 (LISTEN)
func parseLsofListening(out string) []listeningPort {
	seen := make(map[int]bool)
	var ports []listeningPort

	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 9 || strings.EqualFold(fields[0], "COMMAND") {
			continue
		}
		// The address is the field right before the "(LISTEN)" marker.
		addr := ""
		for i, f := range fields {
			if strings.HasPrefix(f, "(LISTEN") && i > 0 {
				addr = fields[i-1]
				break
			}
		}
		if addr == "" {
			continue
		}
		port, ok := portFromAddress(addr)
		if !ok || seen[port] {
			continue
		}
		pid, err := strconv.Atoi(fields[1])
		if err != nil {
			continue
		}
		seen[port] = true
		ports = append(ports, listeningPort{Port: port, PID: pid, Process: fields[0]})
	}
	return ports
}

// parseSSListening reads `ss -ltnp` rows:
//
//	LISTEN 0 128 127.0.0.1:5000 0.0.0.0:* users:(("python",pid=123,fd=3))
func parseSSListening(out string) []listeningPort {
	seen := make(map[int]bool)
	var ports []listeningPort

	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 || !strings.EqualFold(fields[0], "LISTEN") {
			continue
		}
		port, ok := portFromAddress(fields[3])
		if !ok || seen[port] {
			continue
		}
		entry := listeningPort{Port: port}
		if idx := strings.Index(line, `users:(("`); idx >= 0 {
			rest := line[idx+len(`users:(("`):]
			if end := strings.Index(rest, `"`); end > 0 {
				entry.Process = rest[:end]
			}
			if pidIdx := strings.Index(rest, "pid="); pidIdx >= 0 {
				digits := rest[pidIdx+4:]
				cut := strings.IndexFunc(digits, func(r rune) bool { return r < '0' || r > '9' })
				if cut > 0 {
					entry.PID, _ = strconv.Atoi(digits[:cut])
				}
			}
		}
		seen[port] = true
		ports = append(ports, entry)
	}
	return ports
}

// portFromAddress pulls the port out of "127.0.0.1:5000", "[::]:5000" or
// "0.0.0.0:5000". Anything outside the user port range is rejected so system
// services do not clutter the panel.
func portFromAddress(addr string) (int, bool) {
	idx := strings.LastIndex(addr, ":")
	if idx < 0 || idx == len(addr)-1 {
		return 0, false
	}
	port, err := strconv.Atoi(addr[idx+1:])
	if err != nil || port < minDetectedPort || port > maxDetectedPort {
		return 0, false
	}
	return port, true
}
