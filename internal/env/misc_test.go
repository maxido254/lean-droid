package env

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseJavaMajor(t *testing.T) {
	cases := map[string]int{
		`openjdk version "17.0.9" 2023-10-17`:                                17,
		`java version "1.8.0_351"`:                                           8,
		`openjdk version "21" 2023-09-19`:                                    21,
		`openjdk version "22-ea" 2024-03-19`:                                 22,
		`Picked up JAVA_TOOL_OPTIONS: x` + "\n" + `openjdk version "11.0.2"`: 11,
		`command not found`:                                                  0,
		``:                                                                   0,
	}
	for in, want := range cases {
		if got := ParseJavaMajor(in); got != want {
			t.Errorf("ParseJavaMajor(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestParseDevices(t *testing.T) {
	out := "* daemon not running; starting now at tcp:5037\r\n* daemon started successfully\r\nList of devices attached\r\nemulator-5554\tdevice\r\nR58M\toffline\r\n\r\n"
	want := []Device{{"emulator-5554", "device"}, {"R58M", "offline"}}
	if got := ParseDevices(out); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	if got := ParseDevices("List of devices attached\n\n"); len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestParsePackagePaths(t *testing.T) {
	out := "package:/data/app/~~abc==/com.x.game-xyz==/base.apk\r\npackage:/data/app/~~abc==/com.x.game-xyz==/split_config.arm64_v8a.apk\r\n"
	got := ParsePackagePaths(out)
	if len(got) != 2 || got[0] != "/data/app/~~abc==/com.x.game-xyz==/base.apk" {
		t.Errorf("got %v", got)
	}
	if len(ParsePackagePaths("")) != 0 {
		t.Error("empty must give none")
	}
}

func TestPathsLayout(t *testing.T) {
	t.Setenv("LEANDROID_HOME", t.TempDir())
	p := DefaultPaths()
	if p.SDK() == "" || p.AVDConfig() == "" || p.Adb() == "" {
		t.Error("empty paths")
	}
}

func TestParseJavaHome(t *testing.T) {
	out := "Property settings:\r\n    java.class.version = 61.0\r\n    java.home = C:\\Program Files\\Microsoft\\jdk-17.0.9.9-hotspot\r\n    java.io.tmpdir = C:\\tmp\r\nopenjdk version \"17.0.9\"\r\n"
	if got := ParseJavaHome(out); got != `C:\Program Files\Microsoft\jdk-17.0.9.9-hotspot` {
		t.Errorf("got %q", got)
	}
	if ParseJavaHome("no such thing") != "" {
		t.Error("expected empty")
	}
}

func TestEnvironReplacesBrokenJavaHome(t *testing.T) {
	t.Setenv("JAVA_HOME", `C:\Program Files\Common Files\Oracle\Java`)
	p := Paths{Root: t.TempDir()}
	n := 0
	var val string
	for _, kv := range p.Environ("/good/jdk") {
		if strings.HasPrefix(kv, "JAVA_HOME=") {
			n++
			val = kv
		}
	}
	if n != 1 || val != "JAVA_HOME=/good/jdk" {
		t.Errorf("JAVA_HOME entries=%d value=%q", n, val)
	}
	for _, kv := range p.Environ("") {
		if strings.HasPrefix(kv, "JAVA_HOME=") {
			t.Errorf("broken JAVA_HOME leaked: %s", kv)
		}
	}
}
