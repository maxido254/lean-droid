package env

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// GPU modes. "host" passes the graphics card straight through (fastest, but
// some AMD/Intel integrated GPU drivers crash apps or show a black screen).
// "gles" is "host" with Vulkan hidden from apps, so games that offer both
// Vulkan and OpenGL ES use OpenGL ES. Games that REQUIRE Vulkan then refuse to
// run ("this device's hardware can't play ..."); use "software" for those.
// "angle" renders through Direct3D, which is slower but works on far more
// drivers. "software" renders on the CPU: slowest, but always works.
const (
	GPUHost     = "host"
	GPUGLES     = "gles"
	GPUAngle    = "angle"
	GPUSoftware = "software"
)

// EmulatorArgs are the flags LeanDroid starts the emulator with for a GPU mode.
func EmulatorArgs(gpu string) []string {
	feature, mode := "WindowsHypervisorPlatform", "host"
	switch gpu {
	case GPUAngle:
		mode = "angle_indirect"
	case GPUSoftware:
		// Vulkan stays on: SwiftShader provides it on the CPU, with every
		// memory type a game may ask for. Games that require Vulkan (and crash
		// on a host GPU whose memory types gfxstream cannot map) need this.
		mode = "swangle_indirect"
		feature += ",Vulkan"
	case GPUGLES:
		feature += ",-Vulkan"
	default:
		feature += ",Vulkan"
	}
	return []string{
		"-avd", AVDName,
		"-feature", feature,
		"-gpu", mode,
		// No quick-boot snapshot: saving 5 GB of RAM on every close made the
		// window look frozen for a minute or more. Games and data live on the
		// data partition and are unaffected; Android just cold-boots each time.
		"-no-snapshot",
		"-no-boot-anim", "-netfast", "-netspeed", "full", "-netdelay", "none",
	}
}

// StartEmulator launches the emulator detached from this console, logging to
// emulator.log. The returned channel is closed when the process exits.
func (p Paths) StartEmulator(javaHome, gpu string) (*exec.Cmd, <-chan struct{}, error) {
	log, err := os.Create(p.Log())
	if err != nil {
		return nil, nil, err
	}
	cmd := exec.Command(p.Emulator(), EmulatorArgs(gpu)...)
	cmd.Env = p.Environ(javaHome)
	cmd.Stdout, cmd.Stderr = log, log
	detach(cmd)
	if err := cmd.Start(); err != nil {
		log.Close()
		return nil, nil, err
	}
	os.WriteFile(p.PIDFile(), []byte(strconv.Itoa(cmd.Process.Pid)), 0o644)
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

// PIDFile records the process id of the emulator LeanDroid last started.
func (p Paths) PIDFile() string { return filepath.Join(p.Root, "emulator.pid") }

// ForceKill ends the emulator LeanDroid started, and everything it spawned,
// when a normal shutdown does not work. It only touches a process that is
// still an emulator, so a recycled process id cannot hit something else.
func (p Paths) ForceKill() error {
	b, err := os.ReadFile(p.PIDFile())
	if err != nil {
		return err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 {
		return fmt.Errorf("bad pid file")
	}
	defer os.Remove(p.PIDFile())
	return killEmulatorTree(pid)
}
