package host

import (
	"os"
	"path/filepath"
)

// DesktopDir returns the folder Windows shows as the user's Desktop. When
// OneDrive backs up the Desktop, that is a folder inside OneDrive rather than
// the plain profile folder, so OneDrive's copy is preferred when it exists.
func DesktopDir() string { return desktopDir(os.Getenv, isDir) }

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

func desktopDir(getenv func(string) string, isDir func(string) bool) string {
	var candidates []string
	for _, k := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial"} {
		if v := getenv(k); v != "" {
			candidates = append(candidates, filepath.Join(v, "Desktop"))
		}
	}
	home := getenv("USERPROFILE")
	if home == "" {
		home = getenv("HOME")
	}
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	plain := filepath.Join(home, "Desktop")
	candidates = append(candidates, plain)
	for _, c := range candidates {
		if isDir(c) {
			return c
		}
	}
	return plain
}
