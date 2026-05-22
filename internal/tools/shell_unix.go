//go:build !windows

package tools

import (
	"context"
	"os/exec"
)

func shellCommand(command string) *exec.Cmd {
	return exec.Command("bash", "-c", command)
}

func shellCommandContext(ctx context.Context, command string) *exec.Cmd {
	return exec.CommandContext(ctx, "bash", "-c", command)
}
