//go:build !windows

package gui

import "os/exec"

// OpenWindow opens url in the default browser (development only; LeanDroid
// itself targets Windows).
func OpenWindow(url, profileDir string) (*exec.Cmd, error) {
	return nil, exec.Command("xdg-open", url).Start()
}
