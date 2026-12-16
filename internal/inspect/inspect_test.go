package inspect

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
)

func elf(machine uint16, extra string) []byte {
	h := make([]byte, 64)
	copy(h, "\x7fELF")
	binary.LittleEndian.PutUint16(h[18:], machine)
	return append(h, extra...)
}

func makeAPK(t *testing.T, dir, name string, files map[string][]byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for n, d := range files {
		w, _ := zw.Create(n)
		w.Write(d)
	}
	zw.Close()
	f.Close()
	return p
}

func TestElfMachine(t *testing.T) {
	cases := []struct {
		data []byte
		want string
	}{
		{elf(0xB7, ""), "arm64-v8a"},
		{elf(0x3E, ""), "x86_64"},
		{elf(0x28, ""), "armeabi-v7a"},
		{elf(0x99, ""), "unknown"},
		{[]byte(strings.Repeat("notelf", 10)), ""},
		{nil, ""},
	}
	for _, c := range cases {
		if got := ElfMachine(c.data); got != c.want {
			t.Errorf("ElfMachine = %q, want %q", got, c.want)
		}
	}
}

func TestScanFindsMarkerAcrossChunkBoundary(t *testing.T) {
	// Put the marker so that it straddles the 1 MiB read boundary.
	marker := "vkCreateInstance"
	data := bytes.Repeat([]byte("a"), 1<<20-5)
	data = append(data, marker...)
	data = append(data, bytes.Repeat([]byte("b"), 100)...)
	found, _, err := scan(bytes.NewReader(data), apiMarkers, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !found["Vulkan"] {
		t.Fatal("marker split across chunks was missed")
	}
	// iotest-style one-byte reader must work too.
	found, _, _ = scan(iotest.OneByteReader(strings.NewReader("xx libGLESv3.so yy")), apiMarkers, 0)
	if !found["OpenGL ES 3.x"] {
		t.Fatal("marker missed with tiny reads")
	}
}

func TestUnityArm64WithAPIsAndDeps(t *testing.T) {
	apk := makeAPK(t, t.TempDir(), "g.apk", map[string][]byte{
		"lib/arm64-v8a/libunity.so":  elf(0xB7, "vkCreateInstance libGLESv3.so"),
		"lib/arm64-v8a/libil2cpp.so": elf(0xB7, ""),
		"classes.dex":                []byte("com/google/firebase com/google/android/play/core/integrity"),
	})
	r, err := APKs([]string{apk})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Unity", "Unity (IL2CPP)"}; !reflect.DeepEqual(r.Engines, want) {
		t.Errorf("engines = %v, want %v", r.Engines, want)
	}
	if want := []string{"Firebase", "Play Integrity"}; !reflect.DeepEqual(r.Dependencies, want) {
		t.Errorf("deps = %v, want %v", r.Dependencies, want)
	}
	if want := []string{"OpenGL ES 3.x", "Vulkan"}; !reflect.DeepEqual(r.APIs, want) {
		t.Errorf("apis = %v, want %v", r.APIs, want)
	}
	if r.DexFiles != 1 {
		t.Errorf("dex = %d", r.DexFiles)
	}
	if !strings.Contains(Verdict(r.Libs), "ARM64 only") {
		t.Errorf("verdict = %q", Verdict(r.Libs))
	}
}

func TestX86_64NeedsNoTranslation(t *testing.T) {
	apk := makeAPK(t, t.TempDir(), "x.apk", map[string][]byte{"lib/x86_64/libUE4.so": elf(0x3E, "")})
	r, err := APKs([]string{apk})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.Engines, []string{"Unreal Engine 4"}) {
		t.Errorf("engines = %v", r.Engines)
	}
	if !strings.Contains(Verdict(r.Libs), "without CPU translation") {
		t.Errorf("verdict = %q", Verdict(r.Libs))
	}
}

func TestPureJava(t *testing.T) {
	apk := makeAPK(t, t.TempDir(), "j.apk", map[string][]byte{"classes.dex": []byte("x"), "classes2.dex": []byte("y")})
	r, err := APKs([]string{apk})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Libs) != 0 || len(r.Engines) != 0 || r.DexFiles != 2 || len(r.APIs) != 0 {
		t.Errorf("unexpected report %+v", r)
	}
	if !strings.Contains(Verdict(r.Libs), "No native libraries") {
		t.Error("verdict")
	}
}

func TestSplitAPKsAreMerged(t *testing.T) {
	dir := t.TempDir()
	base := makeAPK(t, dir, "base.apk", map[string][]byte{"classes.dex": []byte("com/google/firebase")})
	split := makeAPK(t, dir, "split.apk", map[string][]byte{"lib/arm64-v8a/libgodot_android.so": elf(0xB7, "")})
	r, err := APKs([]string{base, split})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.Engines, []string{"Godot"}) || !reflect.DeepEqual(r.Dependencies, []string{"Firebase"}) {
		t.Errorf("merge failed: %+v", r)
	}
	if _, ok := r.Libs["arm64-v8a"]; !ok {
		t.Error("missing abi")
	}
}

func TestNotElfLibIsLabelled(t *testing.T) {
	apk := makeAPK(t, t.TempDir(), "n.apk", map[string][]byte{"lib/arm64-v8a/libx.so": []byte("garbage that is long enough")})
	r, _ := APKs([]string{apk})
	if r.Libs["arm64-v8a"][0].Arch != "not-elf" {
		t.Errorf("arch = %q", r.Libs["arm64-v8a"][0].Arch)
	}
}

func TestSummaryJSONShape(t *testing.T) {
	apk := makeAPK(t, t.TempDir(), "g.apk", map[string][]byte{"lib/arm64-v8a/libunity.so": elf(0xB7, "")})
	r, _ := APKs([]string{apk})
	out, err := json.Marshal(Summarize([]string{apk}, r))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"files", "engine", "abis", "native_lib_count", "dex_files", "dependencies", "graphics_audio_apis", "verdict"} {
		if _, ok := m[k]; !ok {
			t.Errorf("missing key %q", k)
		}
	}
	if m["dependencies"] == nil || m["graphics_audio_apis"] == nil {
		t.Error("empty lists must serialise as [] not null")
	}
}

func TestSummarizePureJavaEngineLabel(t *testing.T) {
	s := Summarize(nil, &Report{Libs: map[string][]NativeLib{}})
	if !reflect.DeepEqual(s.Engine, []string{"unknown / pure Java"}) {
		t.Errorf("engine = %v", s.Engine)
	}
	txt := Text(s)
	if !strings.Contains(txt, "nothing detected") {
		t.Errorf("text = %q", txt)
	}
}

func TestPlayServicesNote(t *testing.T) {
	s := Summarize(nil, &Report{Libs: map[string][]NativeLib{}, Dependencies: []string{"Play Integrity"}})
	if !strings.Contains(Text(s), "Play Integrity checks may still reject") {
		t.Error("expected note")
	}
}

func TestBadFiles(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.apk")
	os.WriteFile(bad, []byte("junk"), 0o644)
	if _, err := APKs([]string{bad}); err == nil {
		t.Error("expected error for non-zip")
	}
	if _, err := APKs([]string{filepath.Join(dir, "missing.apk")}); err == nil {
		t.Error("expected error for missing file")
	}
}
