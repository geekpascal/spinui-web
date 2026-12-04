package tui

import (
	"os"
	"strings"

	"golang.org/x/term"
)

// MotionAllowed says whether out is a terminal that should get animation:
// the welcome's intro, the installer banner's, the glint on the mark. Not
// when out is a pipe or a file, a dumb terminal, NO_COLOR or
// SPINUI_NO_ANIMATION=1 is set, under CI, or over SSH, where every frame
// crosses the network.
func MotionAllowed(out *os.File) bool {
	return motionAllowed(os.Getenv, out != nil && term.IsTerminal(int(out.Fd())))
}

func motionAllowed(getenv func(string) string, terminal bool) bool {
	if !terminal {
		return false
	}
	flag := func(name string) bool {
		v := strings.ToLower(strings.TrimSpace(getenv(name)))
		return v != "" && v != "0" && v != "false"
	}
	switch {
	case strings.TrimSpace(getenv("TERM")) == "dumb":
	case getenv("NO_COLOR") != "":
	case strings.TrimSpace(getenv("SPINUI_NO_ANIMATION")) == "1":
	case flag("CI"), flag("GITHUB_ACTIONS"):
	case getenv("SSH_CONNECTION") != "", getenv("SSH_TTY") != "":
	default:
		return true
	}
	return false
}
