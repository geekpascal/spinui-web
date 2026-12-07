//go:build windows

package cli

import (
	"errors"
	"os"
	"os/exec"

	"spinui/internal/config"
	"spinui/internal/update"
)

func restartProcess(args []string) error {
	exe, err := update.Target()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = config.Environ() // the new process reads the settings files afresh
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err = cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		os.Exit(exit.ExitCode())
	}
	if err != nil {
		return err
	}
	os.Exit(0)
	return nil
}
