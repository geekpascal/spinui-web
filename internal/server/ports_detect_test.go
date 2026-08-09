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

func TestParseTasklistCSV(t *testing.T) {
	t.Parallel()

	const out = `"python.exe","12345","Console","1","30,000 K"
"node.exe","2222","Console","1","120,500 K"
"svchost.exe","1044","Services","0","8,120 K"
`

	names := parseTasklistCSV(out)
	if names[12345] != "python" {
		t.Errorf("pid 12345 = %q, want %q", names[12345], "python")
	}
	if names[2222] != "node" {
		t.Errorf("pid 2222 = %q, want %q", names[2222], "node")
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

func TestSystemProcessesAreFiltered(t *testing.T) {
	t.Parallel()

	// Windows desktops keep a dozen service listeners open; none of them is the
	// server the user just started.
	for _, name := range []string{"svchost", "SVCHOST", "lsass", "wininit.exe ", "systemd"} {
		trimmed := name
		if trimmed == "wininit.exe " {
			trimmed = "wininit" // names arrive already stripped of the .exe suffix
		}
		if !isSystemProcess(trimmed) {
			t.Errorf("isSystemProcess(%q) = false, want true", trimmed)
		}
	}
	for _, name := range []string{"python", "node", "go", "postgres", "httpd", ""} {
		if isSystemProcess(name) {
			t.Errorf("isSystemProcess(%q) = true, want false", name)
		}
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
		{"127.0.0.1:80", 0, false},    // below the user port range
		{"127.0.0.1:0", 0, false},     // not a real listener
		{"127.0.0.1", 0, false},       // no port at all
		{"127.0.0.1:", 0, false},      // trailing colon
		{"127.0.0.1:abc", 0, false},   // non-numeric
		{"127.0.0.1:99999", 0, false}, // out of range
		{"0.0.0.0:49664", 0, false},   // OS dynamic range (RPC endpoints)
		{"127.0.0.1:49151", 49151, true},
	}

	for _, tc := range cases {
		got, ok := portFromAddress(tc.addr)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("portFromAddress(%q) = (%d, %v), want (%d, %v)", tc.addr, got, ok, tc.want, tc.ok)
		}
	}
}
