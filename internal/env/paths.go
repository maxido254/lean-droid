// Package env manages LeanDroid's private Android SDK, Java runtime and the
// processes (sdkmanager, adb, emulator) it drives.
package env

import (
	"os"
	"path/filepath"
	"runtime"
)

// AVDName is the name of the virtual device LeanDroid manages.
const AVDName = "LeanDroid"

// SystemImage is the Android image installed by Setup (Google Play, x86_64,
// which includes Google's ARM translation).
const SystemImage = "system-images;android-34;google_apis_playstore;x86_64"

// Paths locates everything LeanDroid installs. All of it lives under Root so
// uninstalling is deleting one folder.
type Paths struct {
	Root string
}

// DefaultPaths uses %LOCALAPPDATA%\LeanDroid, or $LEANDROID_HOME if set.
func DefaultPaths() Paths {
	if h := os.Getenv("LEANDROID_HOME"); h != "" {
		return Paths{Root: h}
	}
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		return Paths{Root: filepath.Join(d, "LeanDroid")}
	}
	home, _ := os.UserHomeDir()
	return Paths{Root: filepath.Join(home, ".leandroid")}
}

func (p Paths) SDK() string     { return filepath.Join(p.Root, "sdk") }
func (p Paths) AVDHome() string { return filepath.Join(p.Root, "avd") }
func (p Paths) JDK() string     { return filepath.Join(p.Root, "jdk") }
func (p Paths) Log() string     { return filepath.Join(p.Root, "emulator.log") }
func (p Paths) AVDDir() string  { return filepath.Join(p.AVDHome(), AVDName+".avd") }
func (p Paths) AVDConfig() string {
	return filepath.Join(p.AVDDir(), "config.ini")
}

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func bat(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".bat"
	}
	return name
}

func (p Paths) Adb() string      { return filepath.Join(p.SDK(), "platform-tools", exe("adb")) }
func (p Paths) Emulator() string { return filepath.Join(p.SDK(), "emulator", exe("emulator")) }
func (p Paths) CmdlineTools() string {
	return filepath.Join(p.SDK(), "cmdline-tools", "latest")
}
func (p Paths) SDKManager() string { return filepath.Join(p.CmdlineTools(), "bin", bat("sdkmanager")) }
func (p Paths) AVDManager() string { return filepath.Join(p.CmdlineTools(), "bin", bat("avdmanager")) }

// Exists reports whether path exists.
func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Environ returns the process environment plus the variables the Android
// tools need, optionally pointing JAVA_HOME at javaHome.
func (p Paths) Environ(javaHome string) []string {
	e := cleanJavaEnv(os.Environ()) // a broken user JAVA_HOME must not win
	e = append(e,
		"ANDROID_SDK_ROOT="+p.SDK(),
		"ANDROID_HOME="+p.SDK(),
		"ANDROID_AVD_HOME="+p.AVDHome(),
	)
	if javaHome != "" {
		e = append(e, "JAVA_HOME="+javaHome)
	}
	return e
}
