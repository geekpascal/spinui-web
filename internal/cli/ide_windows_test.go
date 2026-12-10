//go:build windows

package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

// consoleRole makes the test binary act as the background IDE ("ide") or as
// a program the IDE runs ("program") in TestProgramsTheBackgroundIDERunsOpenNoWindow.
const consoleRole = "SPINUI_TEST_CONSOLE_ROLE"

// The browser IDE that /open starts in the background runs programs all the
// time: netstat for the Ports panel every couple of seconds, git for the
// Source Control view, a project's dev server. Each must share the IDE's
// console, which has no window. A program that gets a console of its own
// gets a window too: started with no console at all (DETACHED_PROCESS), the
// IDE made Windows open and close one for every netstat, every couple of
// seconds, for as long as it ran.
func TestProgramsTheBackgroundIDERunsOpenNoWindow(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ide := exec.Command(exe, "-test.run=^TestConsoleRole$")
	ide.Env = append(os.Environ(), consoleRole+"=ide")
	var out bytes.Buffer
	ide.Stdout, ide.Stderr = &out, &out
	detach(ide) // as startIDEInBackground starts `spinui web --no-open`
	if err := ide.Run(); err != nil {
		t.Fatalf("the stand-in IDE: %v\n%s", err, out.String())
	}

	var line string
	for _, l := range strings.Split(out.String(), "\n") {
		if strings.HasPrefix(l, "console:") {
			line = strings.TrimSpace(l)
		}
	}
	if line == "" {
		t.Fatalf("the program the IDE ran said nothing about its console:\n%s", out.String())
	}
	var window, visible bool
	var sharing int
	if _, err := fmt.Sscanf(line, "console: window=%t visible=%t processes=%d", &window, &visible, &sharing); err != nil {
		t.Fatalf("read %q: %v", line, err)
	}
	if sharing < 2 {
		t.Errorf("the program the IDE ran got a console of its own (%d process on it), so Windows opened a window for it; it should share the IDE's console", sharing)
	}
	if visible {
		t.Errorf("the program the IDE ran had a visible console window (%s)", line)
	}
}

// TestConsoleRole is the stand-in IDE and the program it runs for
// TestProgramsTheBackgroundIDERunsOpenNoWindow; on its own it does nothing.
func TestConsoleRole(t *testing.T) {
	switch os.Getenv(consoleRole) {
	case "ide":
		// Run a program the way the IDE runs netstat: no flags of its own.
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		program := exec.Command(exe, "-test.run=^TestConsoleRole$")
		program.Env = append(os.Environ(), consoleRole+"=program")
		out, err := program.CombinedOutput()
		os.Stdout.Write(out)
		if err != nil {
			t.Fatal(err)
		}
	case "program":
		kernel32 := syscall.NewLazyDLL("kernel32.dll")
		hwnd, _, _ := kernel32.NewProc("GetConsoleWindow").Call()
		visible := false
		if hwnd != 0 {
			r, _, _ := syscall.NewLazyDLL("user32.dll").NewProc("IsWindowVisible").Call(hwnd)
			visible = r != 0
		}
		// The processes attached to this console: just this one when
		// Windows made the console (and its window) for it.
		pids := make([]uint32, 64)
		n, _, _ := kernel32.NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids)))
		fmt.Printf("\nconsole: window=%t visible=%t processes=%d\n", hwnd != 0, visible, n)
	}
}
