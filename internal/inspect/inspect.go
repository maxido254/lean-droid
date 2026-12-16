// Package inspect reports what is inside an Android game (engine, CPU
// architectures, graphics/audio APIs, dependencies) and what an emulator or
// translation layer would need to run it.
package inspect

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"sort"
	"strings"
)

var engines = map[string]string{
	"libunity.so":           "Unity",
	"libil2cpp.so":          "Unity (IL2CPP)",
	"libmono.so":            "Unity (Mono)",
	"libUE4.so":             "Unreal Engine 4",
	"libUnreal.so":          "Unreal Engine",
	"libgodot_android.so":   "Godot",
	"libcocos2dcpp.so":      "Cocos2d-x",
	"libcocos2djs.so":       "Cocos2d-x (JS)",
	"libcocos.so":           "Cocos Creator",
	"libgdx.so":             "libGDX",
	"libdmengine.so":        "Defold",
	"libflutter.so":         "Flutter",
	"libreactnativejni.so":  "React Native",
	"libGameActivity.so":    "GameActivity (custom native engine)",
	"libnative-activity.so": "NativeActivity (custom native engine)",
}

var machines = map[uint16]string{0x3E: "x86_64", 0xB7: "arm64-v8a", 0x28: "armeabi-v7a", 0x03: "x86"}

// Markers are matched as raw byte strings inside native libraries / dex files.
var apiMarkers = map[string]string{
	"Vulkan":          "vkCreateInstance",
	"OpenGL ES 3.x":   "libGLESv3.so",
	"OpenGL ES 2.0":   "libGLESv2.so",
	"EGL":             "eglCreateContext",
	"OpenSL ES audio": "libOpenSLES.so",
	"AAudio":          "AAudio_createStreamBuilder",
}

var dexMarkers = map[string]string{
	"Google Play Services": "com/google/android/gms",
	"Play licensing (LVL)": "com/google/android/vending/licensing",
	"Play Integrity":       "com/google/android/play/core/integrity",
	"Firebase":             "com/google/firebase",
}

// NativeLib is one .so file found under lib/<abi>/.
type NativeLib struct {
	Name string
	Arch string // CPU architecture from the ELF header, or "not-elf"
}

// Report is the raw result of inspecting one or more APKs.
type Report struct {
	Libs         map[string][]NativeLib // keyed by ABI directory name
	Engines      []string
	Dependencies []string
	DexFiles     int
	APIs         []string
}

// ElfMachine returns the CPU architecture named in an ELF header, or "" if the
// data is not an ELF file.
func ElfMachine(data []byte) string {
	if len(data) < 20 || !bytes.HasPrefix(data, []byte("\x7fELF")) {
		return ""
	}
	m := binary.LittleEndian.Uint16(data[18:20])
	if name, ok := machines[m]; ok {
		return name
	}
	return "unknown"
}

// scan reads r in chunks and returns the labels whose marker occurs anywhere
// in the stream. Chunks overlap so a marker split across a boundary is still
// found, and memory use stays flat even for 300 MB engine libraries. The first
// head bytes are also returned (used for the ELF header).
func scan(r io.Reader, markers map[string]string, headLen int) (found map[string]bool, head []byte, err error) {
	found = map[string]bool{}
	maxLen := 0
	for _, m := range markers {
		if len(m) > maxLen {
			maxLen = len(m)
		}
	}
	const chunk = 1 << 20
	buf := make([]byte, 0, chunk+maxLen)
	tmp := make([]byte, chunk)
	for {
		n, rerr := r.Read(tmp)
		if n > 0 {
			if head == nil || len(head) < headLen {
				need := headLen - len(head)
				if need > n {
					need = n
				}
				head = append(head, tmp[:need]...)
			}
			buf = append(buf, tmp[:n]...)
			for label, m := range markers {
				if !found[label] && bytes.Contains(buf, []byte(m)) {
					found[label] = true
				}
			}
			if len(buf) > maxLen-1 {
				buf = append(buf[:0], buf[len(buf)-(maxLen-1):]...)
			}
		}
		if rerr == io.EOF {
			return found, head, nil
		}
		if rerr != nil {
			return found, head, rerr
		}
	}
}

// APKs inspects one or more APK files (a base APK plus any split APKs) and
// merges what it finds.
func APKs(paths []string) (*Report, error) {
	rep := &Report{Libs: map[string][]NativeLib{}}
	engineSet, depSet, apiSet := map[string]bool{}, map[string]bool{}, map[string]bool{}

	for _, path := range paths {
		zr, err := zip.OpenReader(path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		err = func() error {
			defer zr.Close()
			for _, f := range zr.File {
				name := f.Name
				base := name[strings.LastIndex(name, "/")+1:]
				switch {
				case strings.HasPrefix(name, "lib/") && strings.HasSuffix(name, ".so"):
					parts := strings.Split(name, "/")
					if len(parts) < 3 {
						continue
					}
					rc, err := f.Open()
					if err != nil {
						return fmt.Errorf("%s: %s: %w", path, name, err)
					}
					apis, head, err := scan(rc, apiMarkers, 20)
					rc.Close()
					if err != nil {
						return fmt.Errorf("%s: %s: %w", path, name, err)
					}
					for label := range apis {
						apiSet[label] = true
					}
					arch := ElfMachine(head)
					if arch == "" {
						arch = "not-elf"
					}
					rep.Libs[parts[1]] = append(rep.Libs[parts[1]], NativeLib{base, arch})
					if e, ok := engines[base]; ok {
						engineSet[e] = true
					}
				case strings.HasSuffix(name, ".dex"):
					rep.DexFiles++
					rc, err := f.Open()
					if err != nil {
						return fmt.Errorf("%s: %s: %w", path, name, err)
					}
					deps, _, err := scan(rc, dexMarkers, 0)
					rc.Close()
					if err != nil {
						return fmt.Errorf("%s: %s: %w", path, name, err)
					}
					for label := range deps {
						depSet[label] = true
					}
				}
			}
			return nil
		}()
		if err != nil {
			return nil, err
		}
	}
	rep.Engines = keys(engineSet)
	rep.Dependencies = keys(depSet)
	rep.APIs = keys(apiSet)
	return rep, nil
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Verdict explains what running this game would take.
func Verdict(libs map[string][]NativeLib) string {
	if len(libs) == 0 {
		return "No native libraries found. If this is a base APK of a split install, " +
			"pass the split APKs too. If it really has none, it is pure Java/Kotlin: " +
			"it runs on the emulator with no CPU translation at all."
	}
	if _, ok := libs["x86_64"]; ok {
		return "x86_64 native libraries present: this game runs on the emulator at full " +
			"speed without CPU translation."
	}
	if _, ok := libs["arm64-v8a"]; ok {
		return "ARM64 only: the game depends on the emulator's ARM-to-x86 translation, " +
			"which works but costs performance. Expect lower frame rates than x86_64 builds."
	}
	return "Only 32-bit or unusual ABIs found: the emulator's translation may not cover " +
		"this game, and it will likely be slow or fail to start."
}

// Summary is the stable, JSON-serialisable view of a Report.
type Summary struct {
	Files          []string            `json:"files"`
	Engine         []string            `json:"engine"`
	ABIs           map[string][]string `json:"abis"`
	NativeLibCount map[string]int      `json:"native_lib_count"`
	DexFiles       int                 `json:"dex_files"`
	Dependencies   []string            `json:"dependencies"`
	APIs           []string            `json:"graphics_audio_apis"`
	Verdict        string              `json:"verdict"`
}

// Summarize turns a Report into a Summary. Slices are never nil so the JSON
// output always has arrays, not null.
func Summarize(paths []string, r *Report) Summary {
	s := Summary{
		Files:          paths,
		Engine:         r.Engines,
		ABIs:           map[string][]string{},
		NativeLibCount: map[string]int{},
		DexFiles:       r.DexFiles,
		Dependencies:   r.Dependencies,
		APIs:           r.APIs,
		Verdict:        Verdict(r.Libs),
	}
	if len(s.Engine) == 0 {
		s.Engine = []string{"unknown / pure Java"}
	}
	if s.Dependencies == nil {
		s.Dependencies = []string{}
	}
	if s.APIs == nil {
		s.APIs = []string{}
	}
	for abi, libs := range r.Libs {
		set := map[string]bool{}
		for _, l := range libs {
			set[l.Arch] = true
		}
		s.ABIs[abi] = keys(set)
		s.NativeLibCount[abi] = len(libs)
	}
	return s
}

// Text renders a Summary for a terminal.
func Text(s Summary) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Engine:        %s\n", strings.Join(s.Engine, ", "))
	fmt.Fprintf(&b, "DEX files:     %d\n", s.DexFiles)
	abis := make([]string, 0, len(s.ABIs))
	for abi := range s.ABIs {
		abis = append(abis, abi)
	}
	sort.Strings(abis)
	for _, abi := range abis {
		fmt.Fprintf(&b, "Native libs:   %s: %d (%s)\n", abi, s.NativeLibCount[abi], strings.Join(s.ABIs[abi], ", "))
	}
	fmt.Fprintf(&b, "Graphics/audio: %s\n", orDefault(strings.Join(s.APIs, ", "), "nothing detected in native libs"))
	fmt.Fprintf(&b, "Depends on:    %s\n", orDefault(strings.Join(s.Dependencies, ", "), "nothing detected"))
	fmt.Fprintf(&b, "\nVerdict: %s\n", s.Verdict)
	for _, d := range s.Dependencies {
		if d == "Google Play Services" || d == "Play Integrity" {
			b.WriteString("Note: needs Google Play Services / Play Integrity. The emulator image used by " +
				"LeanDroid includes Play Services, but Play Integrity checks may still reject an emulator.\n")
			break
		}
	}
	return b.String()
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}
