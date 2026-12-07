//go:build !windows

package cli

import (
	"syscall"

	"spinui/internal/config"
	"spinui/internal/update"
)

func restartProcess(args []string) error {
	exe, err := update.Target()
	if err != nil {
		return err
	}
	// config.Environ leaves out what the settings files supplied, so the new
	// process reads them afresh and sees a key saved since this one started.
	return syscall.Exec(exe, append([]string{exe}, args...), config.Environ())
}
