package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWipeFiles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"userdata-qemu.img", "userdata-qemu.img.qcow2", "config.ini"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "snapshots"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "snapshots", "snap.bin"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := wipeFiles(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.ini")); err != nil {
		t.Fatal("config.ini should stay")
	}
	if _, err := os.Stat(filepath.Join(dir, "userdata-qemu.img")); !os.IsNotExist(err) {
		t.Fatal("userdata image still there")
	}
	if _, err := os.Stat(filepath.Join(dir, "userdata-qemu.img.qcow2")); !os.IsNotExist(err) {
		t.Fatal("qcow still there")
	}
	if _, err := os.Stat(filepath.Join(dir, "snapshots")); !os.IsNotExist(err) {
		t.Fatal("snapshots still there")
	}
}

func TestWipeCancel(t *testing.T) {
	var out bytes.Buffer
	err := wipeDevice(func() (string, bool) { return "no", true }, &out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Cancelled.") {
		t.Fatal(out.String())
	}
}
