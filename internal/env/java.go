package env

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

// MinJava is the oldest Java the Android command-line tools accept.
const MinJava = 17

// JDKURL is Microsoft's stable link to the latest OpenJDK 17 zip (no installer,
// no admin rights, no PATH changes needed).
const JDKURL = "https://aka.ms/download-jdk/microsoft-jdk-17-windows-x64.zip"

var javaVersionRe = regexp.MustCompile(`version "(\d+)(?:\.(\d+))?`)

// ParseJavaMajor extracts the major version from `java -version` output:
// "17.0.9" -> 17, "21" -> 21, legacy "1.8.0_351" -> 8. Returns 0 if unknown.
func ParseJavaMajor(out string) int {
	m := javaVersionRe.FindStringSubmatch(out)
	if m == nil {
		return 0
	}
	major, _ := strconv.Atoi(m[1])
	if major == 1 && m[2] != "" {
		major, _ = strconv.Atoi(m[2])
	}
	return major
}

func javaExe() string { return exe("java") }

func javaVersion(ctx context.Context, javaPath string) int {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := Output(ctx, os.Environ(), javaPath, "-version")
	if err != nil && out == "" {
		return 0
	}
	return ParseJavaMajor(out)
}

// FindJava returns a JAVA_HOME with Java >= MinJava, or "" if none is found.
// LeanDroid's own JDK is preferred, then JAVA_HOME, PATH and the usual install
// folders (a JDK installed seconds ago is not on this process's PATH yet).
func (p Paths) FindJava(ctx context.Context) string {
	var candidates []string
	own, _ := filepath.Glob(filepath.Join(p.JDK(), "*", "bin", javaExe()))
	candidates = append(candidates, own...)
	if h := os.Getenv("JAVA_HOME"); h != "" {
		candidates = append(candidates, filepath.Join(h, "bin", javaExe()))
	}
	if lp, err := lookPath("java"); err == nil {
		candidates = append(candidates, lp)
	}
	for _, pf := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramW6432")} {
		if pf == "" {
			continue
		}
		for _, vendor := range []string{"Microsoft", "Eclipse Adoptium", "Java", "Amazon Corretto", "Zulu", "BellSoft"} {
			m, _ := filepath.Glob(filepath.Join(pf, vendor, "*", "bin", javaExe()))
			candidates = append(candidates, m...)
		}
	}
	seen := map[string]bool{}
	for _, c := range candidates {
		if seen[c] || !Exists(c) {
			continue
		}
		seen[c] = true
		if javaVersion(ctx, c) >= MinJava {
			return filepath.Dir(filepath.Dir(c))
		}
	}
	return ""
}

// InstallJDK downloads Microsoft OpenJDK 17 into LeanDroid's folder and
// returns its JAVA_HOME.
func (p Paths) InstallJDK(ctx context.Context) (string, error) {
	zipPath := filepath.Join(p.Root, "jdk.zip")
	if err := Download(ctx, JDKURL, zipPath, "Java 17"); err != nil {
		return "", err
	}
	defer os.Remove(zipPath)
	if err := os.RemoveAll(p.JDK()); err != nil {
		return "", err
	}
	if err := Unzip(zipPath, p.JDK()); err != nil {
		return "", fmt.Errorf("unpack Java: %w", err)
	}
	if home := p.FindJava(ctx); home != "" {
		return home, nil
	}
	return "", fmt.Errorf("Java was unpacked to %s but could not be run", p.JDK())
}
