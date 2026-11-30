//go:build !windows

package cli

import (
	"os"
	"syscall"

	"spinui/internal/update"
)

func restartProcess(args []string) error {
	exe, err := update.Target()
	if err != nil {
		return err
	}
	return syscall.Exec(exe, append([]string{exe}, args...), os.Environ())
}
