//go:build windows

package ui

import (
	"os"
	"syscall"
)

// enableVT turns on ANSI colour support in the Windows console (Windows 10+).
func enableVT() bool {
	k32 := syscall.NewLazyDLL("kernel32.dll")
	setMode := k32.NewProc("SetConsoleMode")
	h := syscall.Handle(os.Stdout.Fd())
	var mode uint32
	if err := syscall.GetConsoleMode(h, &mode); err != nil {
		return false
	}
	const enableVirtualTerminalProcessing = 0x0004
	r, _, _ := setMode.Call(uintptr(h), uintptr(mode|enableVirtualTerminalProcessing))
	return r != 0
}
