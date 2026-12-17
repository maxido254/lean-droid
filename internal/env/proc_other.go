//go:build !windows

package env

import (
	"context"
	"os/exec"
	"syscall"
)

func toolCommand(ctx context.Context, program string, args []string) (*exec.Cmd, error) {
	return exec.CommandContext(ctx, program, args...), nil
}

func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

func hideWindow(cmd *exec.Cmd) {}

func killEmulatorTree(pid int) error { return syscall.Kill(-pid, syscall.SIGKILL) }
