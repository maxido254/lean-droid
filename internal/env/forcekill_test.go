//go:build !windows

package env

import (
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"
)

func TestForceKillEndsProcessTree(t *testing.T) {
	p := Paths{Root: t.TempDir()}
	// A shell that spawns a child, like emulator.exe spawning qemu.
	cmd := exec.Command("sh", "-c", "sleep 60 & sleep 60")
	detach(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	os.WriteFile(p.PIDFile(), []byte(strconv.Itoa(cmd.Process.Pid)), 0o644)

	if err := p.ForceKill(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("process survived ForceKill")
	}
	if Exists(p.PIDFile()) {
		t.Error("pid file not cleaned up")
	}
	if err := p.ForceKill(); err == nil {
		t.Error("ForceKill with no pid file must report an error")
	}
}
