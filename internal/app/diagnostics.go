package app

import (
	"archive/zip"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"leandroid/internal/env"
	"leandroid/internal/host"
)

// Diagnostics bundles what is needed to debug a problem (versions, health
// check, emulator log, AVD config and, while Android runs, its system log and
// graphics properties) into one zip in destDir and returns its path. The system
// log can contain app names and other device details, so the user decides who
// receives the file.
func (a *App) Diagnostics(ctx context.Context, destDir, version string) (string, error) {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", err
	}
	out := filepath.Join(destDir, "LeanDroid-diagnostics-"+time.Now().Format("20060102-150405")+".zip")
	f, err := os.Create(out)
	if err != nil {
		return "", err
	}
	zw := zip.NewWriter(f)
	add := func(name, content string) {
		if w, err := zw.Create(name); err == nil {
			w.Write([]byte(content))
		}
	}
	addFile := func(name, path string) {
		if b, err := os.ReadFile(path); err == nil {
			add(name, string(b))
		}
	}

	var info strings.Builder
	h := host.Detect()
	fmt.Fprintf(&info, "LeanDroid %s\nTime: %s\nOS/arch: %s/%s\nHost: %d threads, %d MB RAM\nGPUs: %s\n\nHealth check:\n",
		version, time.Now().Format(time.RFC3339), runtime.GOOS, runtime.GOARCH, h.Threads, h.RAMMB, strings.Join(host.GPUs(), "; "))
	for _, c := range a.Doctor(ctx) {
		fmt.Fprintf(&info, "  [%s] %s: %s\n", c.Status, c.Name, c.Detail)
	}
	add("info.txt", info.String())
	addFile("emulator.log", a.Paths.Log())
	addFile("avd-config.ini", a.Paths.AVDConfig())

	if adb := a.adb(); env.Exists(adb.Path) && adb.Running(ctx) {
		run := func(name string, args ...string) {
			cctx, cancel := context.WithTimeout(ctx, 90*time.Second)
			defer cancel()
			o, err := adb.Run(cctx, args...)
			if err != nil {
				o += "\n[command failed: " + err.Error() + "]"
			}
			add(name, o)
		}
		run("logcat.txt", "logcat", "-d", "-b", "all")
		run("crash-log.txt", "logcat", "-d", "-b", "crash")
		run("properties.txt", "shell", "getprop")
		run("features.txt", "shell", "pm list features | grep -i -E 'vulkan|opengl|gles'")
		run("memory.txt", "shell", "cat /proc/meminfo | head -5")
	} else {
		add("note.txt", "Android was not running, so no system log was collected. Start Android, reproduce the problem, then save diagnostics again.\n")
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return "", err
	}
	return out, f.Close()
}
