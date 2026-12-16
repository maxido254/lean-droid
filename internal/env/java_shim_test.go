//go:build !windows

package env

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// Reproduces Oracle's javapath shim: `java` on PATH lives in a folder that is
// NOT a JAVA_HOME, while the real JDK is elsewhere.
func TestFindJavaResolvesShimToRealHome(t *testing.T) {
	root := t.TempDir()
	realHome := filepath.Join(root, "realjdk")
	os.MkdirAll(filepath.Join(realHome, "bin"), 0o755)
	os.WriteFile(filepath.Join(realHome, "bin", "java"), []byte("#!/bin/sh\n"), 0o755)

	shim := filepath.Join(root, "Oracle", "Java", "javapath")
	os.MkdirAll(shim, 0o755)
	script := "#!/bin/sh\necho '    java.home = " + realHome + "' >&2\necho 'openjdk version \"17.0.9\"' >&2\n"
	os.WriteFile(filepath.Join(shim, "java"), []byte(script), 0o755)

	t.Setenv("PATH", shim+":"+os.Getenv("PATH"))
	t.Setenv("JAVA_HOME", filepath.Join(root, "Oracle", "Java")) // broken, like the user's
	t.Setenv("ProgramFiles", "")
	t.Setenv("ProgramW6432", "")

	got := Paths{Root: filepath.Join(root, "ld")}.FindJava(context.Background())
	if got != realHome {
		t.Errorf("FindJava = %q, want %q", got, realHome)
	}
}
