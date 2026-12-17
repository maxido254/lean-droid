package host

import (
	"path/filepath"
	"testing"
)

func TestDesktopDirPrefersExistingOneDriveFolder(t *testing.T) {
	env := map[string]string{"USERPROFILE": filepath.Join("C", "Users", "me"), "OneDrive": filepath.Join("C", "Users", "me", "OneDrive")}
	getenv := func(k string) string { return env[k] }
	oneDrive := filepath.Join(env["OneDrive"], "Desktop")
	plain := filepath.Join(env["USERPROFILE"], "Desktop")

	if got := desktopDir(getenv, func(p string) bool { return p == oneDrive || p == plain }); got != oneDrive {
		t.Errorf("both exist: got %s, want %s", got, oneDrive)
	}
	if got := desktopDir(getenv, func(p string) bool { return p == plain }); got != plain {
		t.Errorf("only plain exists: got %s, want %s", got, plain)
	}
	if got := desktopDir(getenv, func(string) bool { return false }); got != plain {
		t.Errorf("none exist: got %s, want %s", got, plain)
	}
}
