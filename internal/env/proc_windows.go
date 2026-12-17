//go:build windows

package env

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
)

func toolCommand(ctx context.Context, program string, args []string) (*exec.Cmd, error) {
	if !strings.HasSuffix(strings.ToLower(program), ".bat") {
		cmd := exec.CommandContext(ctx, program, args...)
		hideWindow(cmd)
		return cmd, nil
	}
	line, err := CmdLine(program, args)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: line}
	hideWindow(cmd)
	return cmd, nil
}

const createNoWindow = 0x08000000

// hideWindow stops console programs (adb, java, cmd) from flashing a console
// window. Needed because LeanDroid frees its own console when it opens the GUI,
// and Windows then gives every console child a brand-new visible window.
func hideWindow(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}

// detach makes the child survive this console being closed.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow | syscall.CREATE_NEW_PROCESS_GROUP,
	}
}

// killEmulatorTree force-kills pid and its children, but only while pid is
// still emulator.exe (taskkill applies both filters).
func killEmulatorTree(pid int) error {
	cmd := exec.Command("taskkill", "/F", "/T",
		"/FI", fmt.Sprintf("PID eq %d", pid), "/FI", "IMAGENAME eq emulator.exe")
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("taskkill: %s", strings.TrimSpace(string(out)))
	}
	return nil
}
