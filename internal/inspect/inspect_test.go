package inspect

import (
	"archive/zip"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func elf(machine uint16, extra []byte) []byte {
	h := make([]byte, 64)
	copy(h[:4], []byte{0x7f, 'E', 'L', 'F'})
	binary.LittleEndian.PutUint16(h[18:20], machine)
	return append(h, extra...)
}

func makeAPK(t *testing.T, name string, files map[string][]byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for n, data := range files {
		fw, err := w.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestELFMachine(t *testing.T) {
	if ELFMachine(elf(0xB7, nil)) != "arm64-v8a" {
		t.Fatal("arm64")
	}
	if ELFMachine(elf(0x3E, nil)) != "x86_64" {
		t.Fatal("x86_64")
	}
	if ELFMachine(elf(0x28, nil)) != "armeabi-v7a" {
		t.Fatal("arm32")
	}
	if ELFMachine(elf(0x03, nil)) != "x86" {
		t.Fatal("x86")
	}
	if ELFMachine(bytesRepeat("notelf", 10)) != "" {
		t.Fatal("not elf")
	}
	if ELFMachine(nil) != "" {
		t.Fatal("empty")
	}
	if ELFMachine(elf(0x999, nil)) != "unknown" {
		t.Fatal("unknown machine")
	}
}

func bytesRepeat(s string, n int) []byte {
	return []byte(strings.Repeat(s, n))
}

func TestUnityARM64(t *testing.T) {
	apk := makeAPK(t, "g.apk", map[string][]byte{
		"lib/arm64-v8a/libunity.so":  elf(0xB7, []byte("vkCreateInstance libGLESv3.so")),
		"lib/arm64-v8a/libil2cpp.so": elf(0xB7, nil),
		"classes.dex":                []byte("com/google/firebase com/google/android/play/core/integrity"),
	})
	r, err := Inspect([]string{apk})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(r.Engines, ",") != "Unity,Unity (IL2CPP)" {
		t.Fatalf("engines %v", r.Engines)
	}
	if strings.Join(r.Deps, ",") != "Firebase,Play Integrity" {
		t.Fatalf("deps %v", r.Deps)
	}
	if strings.Join(r.APIs, ",") != "OpenGL ES 3.x,Vulkan" {
		t.Fatalf("apis %v", r.APIs)
	}
	if r.DexFiles != 1 {
		t.Fatal(r.DexFiles)
	}
	if !strings.Contains(r.Verdict, "ARM64 only") {
		t.Fatal(r.Verdict)
	}
	text := Human(r)
	if !strings.Contains(text, "Note: needs Play Services/Integrity") {
		t.Fatal(text)
	}
	raw, err := JSON(r, []string{apk})
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["verdict"] == "" || doc["graphics_audio_apis"] == nil {
		t.Fatalf("%s", raw)
	}
}

func TestX86_64(t *testing.T) {
	apk := makeAPK(t, "x.apk", map[string][]byte{
		"lib/x86_64/libUE4.so": elf(0x3E, nil),
	})
	r, err := Inspect([]string{apk})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(r.Engines, ",") != "Unreal Engine 4" {
		t.Fatal(r.Engines)
	}
	if !strings.Contains(r.Verdict, "without CPU translation") {
		t.Fatal(r.Verdict)
	}
}

func TestPureJava(t *testing.T) {
	apk := makeAPK(t, "j.apk", map[string][]byte{
		"classes.dex":  []byte("x"),
		"classes2.dex": []byte("y"),
	})
	r, err := Inspect([]string{apk})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.ABIOrder) != 0 || len(r.Engines) != 0 || r.DexFiles != 2 || len(r.APIs) != 0 {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(r.Verdict, "No native libraries") {
		t.Fatal(r.Verdict)
	}
	if !strings.Contains(Human(r), "unknown / pure Java") {
		t.Fatal(Human(r))
	}
}

func TestSplitAPKs(t *testing.T) {
	base := makeAPK(t, "base.apk", map[string][]byte{"classes.dex": []byte("com/google/firebase")})
	split := makeAPK(t, "split.apk", map[string][]byte{"lib/arm64-v8a/libgodot_android.so": elf(0xB7, nil)})
	r, err := Inspect([]string{base, split})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(r.Engines, ",") != "Godot" || strings.Join(r.Deps, ",") != "Firebase" {
		t.Fatalf("%+v", r)
	}
	if _, ok := r.ABIs["arm64-v8a"]; !ok {
		t.Fatal(r.ABIs)
	}
}

func TestAllEnginesAnd32Bit(t *testing.T) {
	files := map[string]string{
		"libunity.so":           "Unity",
		"libil2cpp.so":          "Unity (IL2CPP)",
		"libmono.so":            "Unity (Mono)",
		"libUE4.so":             "Unreal Engine 4",
		"libUnreal.so":          "Unreal Engine",
		"libgodot_android.so":   "Godot",
		"libcocos2dcpp.so":      "Cocos2d-x",
		"libcocos2djs.so":       "Cocos2d-x (JS)",
		"libgdx.so":             "libGDX",
		"libGameActivity.so":    "GameActivity (custom native engine)",
		"libnative-activity.so": "NativeActivity (custom native engine)",
	}
	for file, want := range files {
		apk := makeAPK(t, file+".apk", map[string][]byte{
			"lib/armeabi-v7a/" + file: elf(0x28, nil),
		})
		r, err := Inspect([]string{apk})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(r.Engines, ",") != want {
			t.Fatalf("%s: %v", file, r.Engines)
		}
		if !strings.Contains(r.Verdict, "32-bit") {
			t.Fatal(r.Verdict)
		}
	}
}

func TestBothX86AndARMPrefersX86(t *testing.T) {
	apk := makeAPK(t, "both.apk", map[string][]byte{
		"lib/arm64-v8a/libunity.so": elf(0xB7, nil),
		"lib/x86_64/libunity.so":    elf(0x3E, nil),
	})
	r, err := Inspect([]string{apk})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.Verdict, "without CPU translation") {
		t.Fatal(r.Verdict)
	}
}

func TestBadAndMissing(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "bad.apk")
	if err := os.WriteFile(bad, []byte("junk"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect([]string{bad}); err == nil {
		t.Fatal("expected bad zip error")
	}
	if _, err := Inspect([]string{filepath.Join(t.TempDir(), "missing.apk")}); err == nil {
		t.Fatal("expected missing file error")
	}
}
