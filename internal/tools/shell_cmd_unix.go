//go:build !windows

package tools

import (
	"context"
	"os/exec"
)

// newShellCommand runs the command through sh, which parses quoting itself.
func newShellCommand(ctx context.Context, command string) *exec.Cmd {
	return exec.CommandContext(ctx, "sh", "-c", command)
}
