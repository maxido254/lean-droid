package env

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Device is one line of `adb devices`.
type Device struct {
	Serial string
	State  string
}

// ParseDevices parses `adb devices` output.
func ParseDevices(out string) []Device {
	var devs []Device
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && f[0] != "List" && !strings.HasPrefix(line, "*") {
			devs = append(devs, Device{f[0], f[1]})
		}
	}
	return devs
}

// ParsePackagePaths parses `adb shell pm path <pkg>` output.
func ParsePackagePaths(out string) []string {
	var paths []string
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if p, ok := strings.CutPrefix(strings.TrimSpace(line), "package:"); ok && p != "" {
			paths = append(paths, p)
		}
	}
	return paths
}

// Adb drives the Android Debug Bridge.
type Adb struct {
	Path string
	Env  []string
}

// Adb returns an adb handle for this install.
func (p Paths) ADB() Adb { return Adb{Path: p.Adb(), Env: p.Environ("")} }

// Run executes adb and returns its combined output.
func (a Adb) Run(ctx context.Context, args ...string) (string, error) {
	out, err := Output(ctx, a.Env, a.Path, args...)
	return strings.TrimSpace(out), err
}

// Emulator returns the first emulator device, if any.
func (a Adb) Emulator(ctx context.Context) (Device, bool) {
	out, err := a.Run(ctx, "devices")
	if err != nil {
		return Device{}, false
	}
	for _, d := range ParseDevices(out) {
		if strings.HasPrefix(d.Serial, "emulator-") {
			return d, true
		}
	}
	return Device{}, false
}

// Running reports whether an emulator is attached and online.
func (a Adb) Running(ctx context.Context) bool {
	d, ok := a.Emulator(ctx)
	return ok && d.State == "device"
}

// WaitBoot polls until Android reports boot completed. giveUp is called every
// poll and may return true to abort early (e.g. the emulator process died).
func (a Adb) WaitBoot(ctx context.Context, timeout time.Duration, tick func(), giveUp func() bool) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil || (giveUp != nil && giveUp()) {
			return false
		}
		if out, err := a.Run(ctx, "shell", "getprop", "sys.boot_completed"); err == nil && out == "1" {
			return true
		}
		if tick != nil {
			tick()
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(2 * time.Second):
		}
	}
	return false
}

// Kill asks the running emulator to shut down.
func (a Adb) Kill(ctx context.Context) error {
	out, err := a.Run(ctx, "emu", "kill")
	if err != nil {
		return fmt.Errorf("adb emu kill: %s", out)
	}
	return nil
}

// WaitGone waits until no emulator is attached.
func (a Adb) WaitGone(ctx context.Context, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if _, ok := a.Emulator(ctx); !ok {
			return true
		}
		time.Sleep(500 * time.Millisecond)
	}
	return false
}
