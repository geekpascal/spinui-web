//go:build windows

package server

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// processTree snapshots every running process with its parent, so port
// detection can tell which listeners descend from SpinUI.
//
// This uses the toolhelp snapshot rather than shelling out: the Ports panel
// polls while it is open, and spawning a process per poll to learn about
// processes is both slow and noisy in the task manager.
func processTree() map[int]procInfo {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))

	tree := make(map[int]procInfo)
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		pid := int(entry.ProcessID)
		tree[pid] = procInfo{
			PID:  pid,
			PPID: int(entry.ParentProcessID),
			Name: strings.TrimSuffix(windows.UTF16ToString(entry.ExeFile[:]), ".exe"),
		}
	}
	if len(tree) == 0 {
		return nil
	}
	return tree
}
