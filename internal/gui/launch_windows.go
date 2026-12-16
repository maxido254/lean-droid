//go:build windows

package gui

import (
	"os"
	"os/exec"
	"path/filepath"
)

// OpenWindow shows url in a standalone app-style window (no tabs or address
// bar) using Microsoft Edge, which ships with Windows 10/11, or Chrome. The
// returned Cmd (nil when falling back to the default browser) exits when the
// user closes the window.
func OpenWindow(url, profileDir string) (*exec.Cmd, error) {
	var roots []string
	for _, k := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		if v := os.Getenv(k); v != "" {
			roots = append(roots, v)
		}
	}
	rel := []string{
		`Microsoft\Edge\Application\msedge.exe`,
		`Google\Chrome\Application\chrome.exe`,
	}
	for _, r := range rel {
		for _, root := range roots {
			exe := filepath.Join(root, r)
			if _, err := os.Stat(exe); err != nil {
				continue
			}
			cmd := exec.Command(exe,
				"--app="+url,
				"--window-size=1180,760",
				"--user-data-dir="+profileDir,
				"--no-first-run", "--no-default-browser-check",
				"--disable-features=Translate")
			if err := cmd.Start(); err == nil {
				return cmd, nil
			}
		}
	}
	return nil, exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}
