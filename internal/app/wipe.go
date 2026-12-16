package app

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func wipeDevice(read func() (string, bool), out io.Writer) error {
	fmt.Fprint(out, "This deletes ALL games and data in the virtual device. Type YES to continue: ")
	line, ok := read()
	if !ok || strings.TrimSpace(line) != "YES" {
		fmt.Fprintln(out, "Cancelled.")
		return nil
	}
	return wipeOS()
}

// wipeFiles removes the guest userdata images and snapshots in an AVD
// directory. config.ini and the system image links are left alone.
func wipeFiles(avdDir string) error {
	matches, err := filepath.Glob(filepath.Join(avdDir, "userdata-qemu.img*"))
	if err != nil {
		return err
	}
	for _, m := range matches {
		if err := os.Remove(m); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if err := os.RemoveAll(filepath.Join(avdDir, "snapshots")); err != nil {
		return err
	}
	return nil
}
