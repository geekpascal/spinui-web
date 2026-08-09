//go:build !windows

package server

import (
	"os/exec"
	"path"
	"strconv"
	"strings"
)

// processTree snapshots every running process with its parent, so port
// detection can tell which listeners descend from SpinUI.
func processTree() map[int]procInfo {
	out, err := exec.Command("ps", "-Ao", "pid=,ppid=,comm=").Output()
	if err != nil {
		return nil
	}
	tree := parsePSTree(string(out))
	if len(tree) == 0 {
		return nil
	}
	return tree
}

// parsePSTree reads `ps -Ao pid=,ppid=,comm=` rows:
//
//	12345   999 /usr/bin/python3
func parsePSTree(out string) map[int]procInfo {
	tree := make(map[int]procInfo)
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}
		ppid, err := strconv.Atoi(fields[1])
		if err != nil {
			continue
		}
		name := ""
		if len(fields) > 2 {
			name = path.Base(fields[2])
		}
		tree[pid] = procInfo{PID: pid, PPID: ppid, Name: name}
	}
	return tree
}
