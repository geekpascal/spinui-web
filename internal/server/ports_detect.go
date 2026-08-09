package server

import (
	"encoding/csv"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// listeningPort is a TCP port some process on this machine is listening on,
// whether or not SpinUI started it.
type listeningPort struct {
	Port    int    `json:"port"`
	PID     int    `json:"pid"`
	Process string `json:"process"`
}

// Ports below minDetectedPort are system services. Ports at or above
// maxDetectedPort are the OS dynamic range — handed out to RPC endpoints and
// outbound sockets, never something a person types into a browser.
const (
	minDetectedPort = 1024
	maxDetectedPort = 49151
)

// Processes that always hold listening ports on a desktop and are never the
// server the user just started.
var systemProcessNames = map[string]bool{
	"svchost":       true,
	"lsass":         true,
	"wininit":       true,
	"services":      true,
	"spoolsv":       true,
	"system":        true,
	"csrss":         true,
	"smss":          true,
	"dwm":           true,
	"searchapp":     true,
	"systemd":       true,
	"launchd":       true,
	"rpcbind":       true,
	"sshd":          true,
	"cupsd":         true,
	"mdnsresponder": true,
}

func isSystemProcess(name string) bool {
	return systemProcessNames[strings.ToLower(strings.TrimSpace(name))]
}

var (
	detectedPortsMu   sync.Mutex
	detectedPortsAt   time.Time
	detectedPortsLast []listeningPort
)

// detectListeningPorts lists local TCP listeners.
//
// The Ports panel polls every couple of seconds while it is open, so results
// are cached briefly — each poll would otherwise spawn two processes.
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

	sort.Slice(ports, func(i, j int) bool { return ports[i].Port < ports[j].Port })
	detectedPortsLast = ports
	detectedPortsAt = time.Now()
	return ports
}

func detectWindowsListeningPorts() []listeningPort {
	out, err := exec.Command("netstat", "-ano", "-p", "TCP").Output()
	if err != nil {
		return nil
	}
	ports := parseNetstatListening(string(out))
	if len(ports) == 0 {
		return ports
	}

	// Process names arrive only after the netstat pass, so the system-process
	// filter has to run here rather than inside the parser.
	names := windowsProcessNames()
	kept := ports[:0]
	for _, entry := range ports {
		entry.Process = names[entry.PID]
		if isSystemProcess(entry.Process) {
			continue
		}
		kept = append(kept, entry)
	}
	return kept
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

func windowsProcessNames() map[int]string {
	out, err := exec.Command("tasklist", "/FO", "CSV", "/NH").Output()
	if err != nil {
		return map[int]string{}
	}
	return parseTasklistCSV(string(out))
}

// parseTasklistCSV reads `tasklist /FO CSV /NH` rows:
//
//	"python.exe","12345","Console","1","30,000 K"
func parseTasklistCSV(out string) map[int]string {
	names := make(map[int]string)
	reader := csv.NewReader(strings.NewReader(out))
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return names
	}
	for _, record := range records {
		if len(record) < 2 {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(record[1]))
		if err != nil {
			continue
		}
		names[pid] = strings.TrimSuffix(strings.TrimSpace(record[0]), ".exe")
	}
	return names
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
		if isSystemProcess(fields[0]) {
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
		if isSystemProcess(entry.Process) {
			continue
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
