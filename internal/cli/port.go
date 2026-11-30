package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"spinui/internal/config"
	"spinui/internal/server"
)

// SpinUI's default port is often taken: by another dev server, by Apache or
// IIS, or by a range Windows reserved for Hyper-V, WSL or Docker. When the
// user didn't choose the port, the browser IDE moves to another one and
// remembers it here, so the next start can reuse it (the IDE keeps its layout
// and settings per address) and other commands can find the running IDE.
const lastPortFile = "last-port"

// portChosen reports whether the user picked the port, with --port or PORT.
// Only SpinUI's own default moves when it is taken.
func portChosen(fs *flag.FlagSet) bool {
	chosen := strings.TrimSpace(os.Getenv("PORT")) != ""
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "port" {
			chosen = true
		}
	})
	return chosen
}

// allowOtherPort lets srv move off a default port that is taken: first to
// the port it moved to last time, then to any free one.
func allowOtherPort(srv *server.Server, fs *flag.FlagSet) {
	if !portChosen(fs) {
		srv.AllowOtherPorts(lastPort(), "0")
	}
}

// noteMovedPort says so when the server didn't get the port it asked for,
// and remembers the one it got. Port 0 asked for any port, so never moves.
func noteMovedPort(wanted, got string) {
	if got == wanted || wanted == "0" {
		return
	}
	rememberPort(got)
	fmt.Printf("\n  %s\n", mutedStyle.Render(fmt.Sprintf(
		"Port %s is taken or reserved on this machine, so SpinUI is using port %s.", wanted, got)))
}

// lastPort is the port SpinUI last moved to, or "" if it never had to.
func lastPort() string {
	path, err := config.Path(lastPortFile)
	if err != nil {
		return ""
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	p := strings.TrimSpace(string(b))
	if n, err := strconv.Atoi(p); err != nil || n < 1 || n > 65535 {
		return ""
	}
	return p
}

func rememberPort(port string) {
	path, err := config.Path(lastPortFile)
	if err != nil || os.MkdirAll(filepath.Dir(path), 0o700) != nil {
		return
	}
	_ = os.WriteFile(path, []byte(port+"\n"), 0o600)
}

// idePorts are where a browser IDE may be listening: each of ports in
// order, without blanks or repeats.
func idePorts(ports ...string) []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range ports {
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

// findIDE returns the address of a SpinUI server answering on one of ports.
func findIDE(ports ...string) (string, bool) {
	for _, p := range idePorts(ports...) {
		base := "http://127.0.0.1:" + p
		if serverIsSpinUI(base) {
			return base, true
		}
	}
	return "", false
}
