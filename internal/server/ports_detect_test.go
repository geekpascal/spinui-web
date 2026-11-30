package server

import "testing"

func TestParseNetstatListening(t *testing.T) {
	t.Parallel()

	const out = `
Active Connections

  Proto  Local Address          Foreign Address        State           PID
  TCP    0.0.0.0:135            0.0.0.0:0              LISTENING       1044
  TCP    127.0.0.1:5000         0.0.0.0:0              LISTENING       12345
  TCP    127.0.0.1:5000         127.0.0.1:51001        ESTABLISHED     12345
  TCP    0.0.0.0:8085           0.0.0.0:0              LISTENING       6789
  TCP    [::]:5173              [::]:0                 LISTENING       2222
  UDP    0.0.0.0:5353           *:*                                    900
`

	ports := parseNetstatListening(out)
	got := map[int]int{}
	for _, p := range ports {
		got[p.Port] = p.PID
	}

	if len(ports) != 3 {
		t.Fatalf("expected 3 listeners, got %d: %+v", len(ports), ports)
	}
	if got[5000] != 12345 {
		t.Errorf("port 5000 pid = %d, want 12345", got[5000])
	}
	if got[8085] != 6789 {
		t.Errorf("port 8085 pid = %d, want 6789", got[8085])
	}
	// IPv6 "[::]:5173" must parse despite the colons in the address.
	if got[5173] != 2222 {
		t.Errorf("port 5173 pid = %d, want 2222", got[5173])
	}
	// System port 135, the ESTABLISHED duplicate and the UDP row are all out.
	if _, ok := got[135]; ok {
		t.Error("system port 135 should be filtered out")
	}
	if _, ok := got[5353]; ok {
		t.Error("UDP row should be filtered out")
	}
}

func TestParseLsofListening(t *testing.T) {
	t.Parallel()

	const out = `COMMAND     PID USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME
python    12345   me    3u  IPv4 0x9a2b1c3d4e5f6a7b      0t0  TCP 127.0.0.1:5000 (LISTEN)
node       2222   me   21u  IPv6 0x1111222233334444      0t0  TCP *:5173 (LISTEN)
ssh         900   me    5u  IPv4 0x5555666677778888      0t0  TCP 127.0.0.1:22 (LISTEN)
`

	ports := parseLsofListening(out)
	if len(ports) != 2 {
		t.Fatalf("expected 2 listeners, got %d: %+v", len(ports), ports)
	}
	if ports[0].Port != 5000 || ports[0].PID != 12345 || ports[0].Process != "python" {
		t.Errorf("first row = %+v, want port 5000 pid 12345 python", ports[0])
	}
	if ports[1].Port != 5173 || ports[1].Process != "node" {
		t.Errorf("second row = %+v, want port 5173 node", ports[1])
	}
}

func TestParseSSListening(t *testing.T) {
	t.Parallel()

	const out = `State  Recv-Q Send-Q Local Address:Port  Peer Address:Port Process
LISTEN 0      128    127.0.0.1:5000      0.0.0.0:*         users:(("python",pid=12345,fd=3))
LISTEN 0      511    *:5173              *:*               users:(("node",pid=2222,fd=21))
LISTEN 0      128    0.0.0.0:22          0.0.0.0:*         users:(("sshd",pid=900,fd=3))
ESTAB  0      0      127.0.0.1:5000      127.0.0.1:51001
`

	ports := parseSSListening(out)
	if len(ports) != 2 {
		t.Fatalf("expected 2 listeners, got %d: %+v", len(ports), ports)
	}
	if ports[0].Port != 5000 || ports[0].PID != 12345 || ports[0].Process != "python" {
		t.Errorf("first row = %+v, want port 5000 pid 12345 python", ports[0])
	}
	if ports[1].Port != 5173 || ports[1].PID != 2222 || ports[1].Process != "node" {
		t.Errorf("second row = %+v, want port 5173 pid 2222 node", ports[1])
	}
}

// portOwnershipTree models a desktop where SpinUI (pid 100) has started a
// shell that started a dev server, alongside the machine's own services.
func portOwnershipTree() map[int]procInfo {
	return map[int]procInfo{
		1:     {PID: 1, PPID: 0, Name: "services"},
		100:   {PID: 100, PPID: 1, Name: "spinui"},
		200:   {PID: 200, PPID: 100, Name: "cmd"},
		12345: {PID: 12345, PPID: 200, Name: "python"},
		5908:  {PID: 5908, PPID: 1, Name: "postgres"},
		4448:  {PID: 4448, PPID: 1, Name: "httpd"},
	}
}

func TestKeepOwnedPortsDropsForeignServices(t *testing.T) {
	ownedPIDs = map[int]bool{}

	ports := []listeningPort{
		{Port: 5000, PID: 12345},
		{Port: 5432, PID: 5908},
		{Port: 8080, PID: 4448},
		{Port: 8085, PID: 100},
	}

	kept := keepOwnedPorts(ports, portOwnershipTree(), 100)
	got := map[int]string{}
	for _, p := range kept {
		got[p.Port] = p.Process
	}

	// The dev server two levels below us stays, and picks up its name from the
	// process table; the machine's own services do not.
	if got[5000] != "python" {
		t.Errorf("port 5000 = %q, want the owned python listener", got[5000])
	}
	if got[8085] != "spinui" {
		t.Errorf("port 8085 = %q, want SpinUI's own listener", got[8085])
	}
	if _, ok := got[5432]; ok {
		t.Error("postgres is not ours and must not be listed")
	}
	if _, ok := got[8080]; ok {
		t.Error("apache is not ours and must not be listed")
	}
}

func TestKeepOwnedPortsSurvivesTheParentExiting(t *testing.T) {
	ownedPIDs = map[int]bool{}

	tree := portOwnershipTree()
	if kept := keepOwnedPorts([]listeningPort{{Port: 5000, PID: 12345}}, tree, 100); len(kept) != 1 {
		t.Fatalf("first scan kept %d ports, want 1", len(kept))
	}

	// The shell that launched the server exits, orphaning it. The chain back to
	// SpinUI is gone, but the port is still ours and must keep showing.
	delete(tree, 200)
	if kept := keepOwnedPorts([]listeningPort{{Port: 5000, PID: 12345}}, tree, 100); len(kept) != 1 {
		t.Errorf("orphaned dev server dropped from the panel: %+v", kept)
	}

	// Once the server itself exits, the pid is forgotten, so a recycled pid
	// does not inherit its ownership.
	delete(tree, 12345)
	keepOwnedPorts(nil, tree, 100)
	if ownedPIDs[12345] {
		t.Error("pid 12345 exited but is still remembered as ours")
	}
}

func TestKeepOwnedPortsWithoutAProcessTable(t *testing.T) {
	ownedPIDs = map[int]bool{}

	// If the process table cannot be read we cannot tell our servers from the
	// machine's, so the panel shows nothing rather than everything.
	if kept := keepOwnedPorts([]listeningPort{{Port: 5432, PID: 5908}}, nil, 100); len(kept) != 0 {
		t.Errorf("kept %+v with no process table, want none", kept)
	}
}

func TestIsOwnedPIDStopsOnCycles(t *testing.T) {
	ownedPIDs = map[int]bool{}

	// A pid reused between the two snapshots can appear to be its own ancestor.
	tree := map[int]procInfo{
		300: {PID: 300, PPID: 400},
		400: {PID: 400, PPID: 300},
	}
	if isOwnedPID(tree, 100, 300) {
		t.Error("a cycle that never reaches us must not report ownership")
	}
}

func TestPortFromAddress(t *testing.T) {
	t.Parallel()

	cases := []struct {
		addr string
		want int
		ok   bool
	}{
		{"127.0.0.1:5000", 5000, true},
		{"0.0.0.0:8085", 8085, true},
		{"[::]:5173", 5173, true},
		{"*:3000", 3000, true},
		{"127.0.0.1:80", 0, false},     // below the user port range
		{"127.0.0.1:0", 0, false},      // not a real listener
		{"127.0.0.1", 0, false},        // no port at all
		{"127.0.0.1:", 0, false},       // trailing colon
		{"127.0.0.1:abc", 0, false},    // non-numeric
		{"127.0.0.1:99999", 0, false},  // out of range
		{"0.0.0.0:49664", 49664, true}, // ephemeral listen (preview uses these)
		{"127.0.0.1:49151", 49151, true},
		{"127.0.0.1:55870", 55870, true},
	}

	for _, tc := range cases {
		got, ok := portFromAddress(tc.addr)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("portFromAddress(%q) = (%d, %v), want (%d, %v)", tc.addr, got, ok, tc.want, tc.ok)
		}
	}
}
