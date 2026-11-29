package cli

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// OpenBrowser opens url in the user's default browser. It reports false when
// it did not try (SPINUI_NO_BROWSER=1, BROWSER=none, or no opener found), so
// the caller can print the URL instead.
func OpenBrowser(url string) bool {
	if os.Getenv("SPINUI_NO_BROWSER") == "1" || strings.EqualFold(os.Getenv("BROWSER"), "none") {
		return false
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		opener, err := exec.LookPath("xdg-open")
		if err != nil {
			return false
		}
		cmd = exec.Command(opener, url)
	}
	if err := cmd.Start(); err != nil {
		return false
	}
	go func() { _ = cmd.Wait() }()
	return true
}
