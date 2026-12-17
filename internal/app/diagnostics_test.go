package app

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"leandroid/internal/env"
)

func TestDiagnosticsWithoutAndroidRunning(t *testing.T) {
	root := t.TempDir()
	a := &App{Paths: env.Paths{Root: root}}
	os.MkdirAll(a.Paths.AVDDir(), 0o755)
	os.WriteFile(a.Paths.AVDConfig(), []byte("hw.ramSize=5120\n"), 0o644)
	os.WriteFile(a.Paths.Log(), []byte("emulator started\n"), 0o644)

	out, err := a.Diagnostics(context.Background(), filepath.Join(root, "out"), "9.9.9")
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	got := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b := make([]byte, 4096)
		n, _ := rc.Read(b)
		rc.Close()
		got[f.Name] = string(b[:n])
	}
	if !strings.Contains(got["info.txt"], "LeanDroid 9.9.9") {
		t.Errorf("info.txt = %q", got["info.txt"])
	}
	if !strings.Contains(got["emulator.log"], "emulator started") || !strings.Contains(got["avd-config.ini"], "5120") {
		t.Errorf("missing files: %v", got)
	}
	if !strings.Contains(got["note.txt"], "not running") {
		t.Error("expected a note explaining the missing system log")
	}
}
