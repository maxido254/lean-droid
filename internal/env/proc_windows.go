//go:build windows

package env

import (
	"context"
	"os/exec"
	"strings"
	"syscall"
)

func toolCommand(ctx context.Context, program string, args []string) (*exec.Cmd, error) {
	if !strings.HasSuffix(strings.ToLower(program), ".bat") {
		return exec.CommandContext(ctx, program, args...), nil
	}
	line, err := CmdLine(program, args)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: line}
	return cmd, nil
}

// detach makes the child survive this console being closed.
func detach(cmd *exec.Cmd) {
	const detachedProcess = 0x00000008
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: detachedProcess | syscall.CREATE_NEW_PROCESS_GROUP,
	}
}
