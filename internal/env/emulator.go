package env

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"
)

// EmulatorArgs are the flags LeanDroid starts the emulator with.
func EmulatorArgs() []string {
	return []string{
		"-avd", AVDName,
		"-feature", "WindowsHypervisorPlatform,Vulkan",
		"-gpu", "host",
		"-no-boot-anim", "-netfast", "-netspeed", "full", "-netdelay", "none",
	}
}

// StartEmulator launches the emulator detached from this console, logging to
// emulator.log. The returned channel is closed when the process exits.
func (p Paths) StartEmulator(javaHome string) (*exec.Cmd, <-chan struct{}, error) {
	log, err := os.Create(p.Log())
	if err != nil {
		return nil, nil, err
	}
	cmd := exec.Command(p.Emulator(), EmulatorArgs()...)
	cmd.Env = p.Environ(javaHome)
	cmd.Stdout, cmd.Stderr = log, log
	detach(cmd)
	if err := cmd.Start(); err != nil {
		log.Close()
		return nil, nil, err
	}
	exited := make(chan struct{})
	go func() {
		cmd.Wait()
		log.Close()
		close(exited)
	}()
	return cmd, exited, nil
}

// LogTail returns the last n lines of the emulator log.
func (p Paths) LogTail(n int) string {
	b, err := os.ReadFile(p.Log())
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(string(b), "\r", "")), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// AccelCheck runs `emulator -accel-check` and returns its human-readable
// message and whether acceleration is usable.
func (p Paths) AccelCheck(ctx context.Context) (msg string, ok bool) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := Output(ctx, p.Environ(""), p.Emulator(), "-accel-check")
	var keep []string
	for _, l := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || l == "accel" || l == "accel:" || (len(l) <= 2 && l[0] >= '0' && l[0] <= '9') {
			continue
		}
		keep = append(keep, l)
	}
	return strings.Join(keep, " "), err == nil
}
