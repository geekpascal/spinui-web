package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"spinui/internal/config"
	"spinui/internal/update"
)

// ideLogFile is where a browser IDE started by the terminal UI writes what
// `spinui web` would print in a terminal.
const ideLogFile = "ide.log"

// ideStartTimeout is how long /open waits for a browser IDE it started.
var ideStartTimeout = 20 * time.Second

// startIDEProcess starts `spinui web --no-open` in the background and returns
// a channel that closes if that process exits. Tests replace it.
var startIDEProcess = startIDEInBackground

// ensureIDE returns the address of a running browser IDE. When none answers,
// it starts one in the background, which keeps running after the terminal UI
// quits, as one started with `spinui open` in another terminal would.
// started reports whether this call started it.
func ensureIDE() (base string, started bool, err error) {
	if base, ok := findIDE(envPort(), lastPort()); ok {
		return base, false, nil
	}
	exited, err := startIDEProcess()
	if err != nil {
		return "", false, fmt.Errorf("could not start the browser IDE: %w", err)
	}
	deadline := time.Now().Add(ideStartTimeout)
	for {
		// The IDE may move off a taken default port and note the one it got,
		// so the ports are read afresh each time.
		if base, ok := findIDE(envPort(), lastPort()); ok {
			return base, true, nil
		}
		if time.Now().After(deadline) {
			return "", false, fmt.Errorf("the browser IDE did not start within %s%s", ideStartTimeout, ideLogHint())
		}
		select {
		case <-exited:
			// It may have stopped because another IDE took the port first.
			if base, ok := findIDE(envPort(), lastPort()); ok {
				return base, false, nil
			}
			return "", false, errors.New("the browser IDE stopped while starting" + ideLogHint())
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func startIDEInBackground() (<-chan struct{}, error) {
	exe, err := update.Target()
	if err != nil {
		return nil, err
	}
	logPath, err := config.Path(ideLogFile)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o700); err != nil {
		return nil, err
	}
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(exe, "web", "--no-open")
	cmd.Env = config.Environ() // read the settings files afresh, as a restart does
	cmd.Stdout, cmd.Stderr = logFile, logFile
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = home // not a folder the user may want to delete
	}
	detach(cmd)
	if err := cmd.Start(); err != nil {
		logFile.Close()
		return nil, err
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		logFile.Close()
		close(exited)
	}()
	return exited, nil
}

// ideLogHint points at the last lines the background IDE wrote.
func ideLogHint() string {
	logPath, err := config.Path(ideLogFile)
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	if last == "" {
		return fmt.Sprintf(" (see %s)", tildePath(logPath))
	}
	return fmt.Sprintf(": %s (more in %s)", last, tildePath(logPath))
}

// openInIDE shows folder in the browser IDE, starting the IDE when it isn't
// running (/open in the terminal UI). It returns the IDE's address when it
// started it, "" when one was running already.
func openInIDE(folder string) (string, error) {
	base, started, err := ensureIDE()
	if err != nil {
		return "", err
	}
	url, err := requestLaunch(base, folder)
	if err != nil {
		return "", err
	}
	if !OpenBrowser(url) {
		return "", fmt.Errorf("open %s in your browser", url)
	}
	if started {
		return strings.Replace(base, "127.0.0.1", "localhost", 1), nil
	}
	return "", nil
}
