package cli

import "sync"

// After an update, a running spinui keeps the old program in memory. To switch
// to the new one it asks to be restarted: the command records the arguments
// to restart with and returns, Run's clean-up stops MCP servers, dev servers
// and the database as on any exit, and then main starts the spinui now on
// disk in its place (see restartProcess).
var restart struct {
	sync.Mutex
	args []string
}

// requestRestart asks main to start spinui again with args once Run returns.
func requestRestart(args []string) {
	restart.Lock()
	restart.args = append([]string{}, args...)
	restart.Unlock()
}

// RestartArgs returns the arguments a command asked to restart with, or nil.
func RestartArgs() []string {
	restart.Lock()
	defer restart.Unlock()
	return restart.args
}

// Restart replaces this process with the spinui program now on disk, run with
// args. It only returns on failure. On Windows, where a process can't be
// replaced, it runs the new one and exits with its exit code.
func Restart(args []string) error { return restartProcess(args) }
