// Package inspect reads Android APKs and reports the engine, CPU
// architectures, graphics and audio APIs, and Play services dependencies.
package inspect

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"
)

// engines is keyed by the native library file name.
var engines = map[string]string{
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

var machines = map[uint16]string{
	0x3E: "x86_64",
	0xB7: "arm64-v8a",
	0x28: "armeabi-v7a",
	0x03: "x86",
}

var apiMarkers = []struct {
	label  string
	marker []byte
}{
	{"Vulkan", []byte("vkCreateInstance")},
	{"OpenGL ES 3.x", []byte("libGLESv3.so")},
	{"OpenGL ES 2.0", []byte("libGLESv2.so")},
	{"EGL", []byte("eglCreateContext")},
	{"OpenSL ES audio", []byte("libOpenSLES.so")},
	{"AAudio", []byte("AAudio_createStreamBuilder")},
}

var dexMarkers = []struct {
	label  string
	marker []byte
}{
	{"Google Play Services", []byte("com/google/android/gms")},
	{"Play licensing (LVL)", []byte("com/google/android/vending/licensing")},
	{"Play Integrity", []byte("com/google/android/play/core/integrity")},
	{"Firebase", []byte("com/google/firebase")},
}

// Result is the raw inspection. Empty Engines means no known engine.
type Result struct {
	Engines  []string
	ABIOrder []string
	ABIs     map[string][]string
	Counts   map[string]int
	DexFiles int
	Deps     []string
	APIs     []string
	Verdict  string
}

// ELFMachine returns the CPU architecture of an ELF file.
// It returns "" when data is not an ELF.
func ELFMachine(data []byte) string {
	if len(data) < 20 || !bytes.Equal(data[:4], []byte{0x7f, 'E', 'L', 'F'}) {
		return ""
	}
	machine := binary.LittleEndian.Uint16(data[18:20])
	if name, ok := machines[machine]; ok {
		return name
	}
	return "unknown"
}

// Inspect reads one or more APK (or split APK) files.
func Inspect(paths []string) (Result, error) {
	libs := map[string][]string{}
	var abiOrder []string
	engineSet := map[string]struct{}{}
	apiSet := map[string]struct{}{}
	depSet := map[string]struct{}{}
	var nDex int

	for _, p := range paths {
		if err := eachZip(p, func(name string, data []byte) error {
			base := path.Base(name)
			if strings.HasPrefix(name, "lib/") && strings.HasSuffix(name, ".so") {
				parts := strings.Split(name, "/")
				if len(parts) < 3 {
					return nil
				}
				abi := parts[1]
				if _, seen := libs[abi]; !seen {
					abiOrder = append(abiOrder, abi)
				}
				arch := ELFMachine(data)
				if arch == "" {
					arch = "not-elf"
				}
				for _, m := range apiMarkers {
					if bytes.Contains(data, m.marker) {
						apiSet[m.label] = struct{}{}
					}
				}
				libs[abi] = append(libs[abi], arch)
				if eng, ok := engines[base]; ok {
					engineSet[eng] = struct{}{}
				}
				return nil
			}
			if strings.HasSuffix(name, ".dex") {
				nDex++
				for _, m := range dexMarkers {
					if bytes.Contains(data, m.marker) {
						depSet[m.label] = struct{}{}
					}
				}
			}
			return nil
		}); err != nil {
			return Result{}, err
		}
	}

	abis := map[string][]string{}
	counts := map[string]int{}
	for _, abi := range abiOrder {
		arches := uniqueSorted(libs[abi])
		abis[abi] = arches
		counts[abi] = len(libs[abi])
	}
	res := Result{
		Engines:  setSorted(engineSet),
		ABIOrder: abiOrder,
		ABIs:     abis,
		Counts:   counts,
		DexFiles: nDex,
		Deps:     setSorted(depSet),
		APIs:     setSorted(apiSet),
		Verdict:  verdict(abiOrder),
	}
	return res, nil
}

func verdict(abis []string) string {
	if len(abis) == 0 {
		return "No native libraries found. If this is a base APK of a split install, " +
			"pass the split APKs too. If it really has none, it is pure " +
			"Java/Kotlin: the easiest case for a DEX-based translation layer."
	}
	set := map[string]struct{}{}
	for _, a := range abis {
		set[a] = struct{}{}
	}
	if _, ok := set["x86_64"]; ok {
		return "x86_64 native libraries present: they can run on an x86 PC without " +
			"CPU translation. A layer needs an ELF loader, a Bionic libc shim, " +
			"JNI and graphics/audio."
	}
	if _, ok := set["arm64-v8a"]; ok {
		return "ARM64 only: a layer also needs an ARM64-to-x86_64 CPU translator " +
			"(Box64/FEX-class). That is the hardest and slowest part."
	}
	return "Only 32-bit or unusual ABIs found: very hard to support."
}

func setSorted(s map[string]struct{}) []string {
	out := make([]string, 0, len(s))
	for k := range s {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func uniqueSorted(in []string) []string {
	s := map[string]struct{}{}
	for _, v := range in {
		s[v] = struct{}{}
	}
	return setSorted(s)
}

type jsonReport struct {
	Files             []string            `json:"files"`
	Engine            []string            `json:"engine"`
	ABIs              map[string][]string `json:"abis"`
	NativeLibCount    map[string]int      `json:"native_lib_count"`
	DexFiles          int                 `json:"dex_files"`
	Dependencies      []string            `json:"dependencies"`
	GraphicsAudioAPIs []string            `json:"graphics_audio_apis"`
	Verdict           string              `json:"verdict"`
}

func (r Result) report(files []string) jsonReport {
	engines := r.Engines
	if len(engines) == 0 {
		engines = []string{"unknown / pure Java"}
	}
	abis := r.ABIs
	if abis == nil {
		abis = map[string][]string{}
	}
	counts := r.Counts
	if counts == nil {
		counts = map[string]int{}
	}
	deps := r.Deps
	if deps == nil {
		deps = []string{}
	}
	apis := r.APIs
	if apis == nil {
		apis = []string{}
	}
	if files == nil {
		files = []string{}
	}
	return jsonReport{
		Files:             files,
		Engine:            engines,
		ABIs:              abis,
		NativeLibCount:    counts,
		DexFiles:          r.DexFiles,
		Dependencies:      deps,
		GraphicsAudioAPIs: apis,
		Verdict:           r.Verdict,
	}
}

// JSON renders a report. Keys match the historical apkinspect.py output.
func JSON(r Result, files []string) ([]byte, error) {
	buf, err := json.MarshalIndent(r.report(files), "", "  ")
	if err != nil {
		return nil, err
	}
	return append(buf, '\n'), nil
}

// Human renders the text report.
func Human(r Result) string {
	rep := r.report(nil)
	var b strings.Builder
	b.WriteString("Engine:        " + strings.Join(rep.Engine, ", ") + "\n")
	b.WriteString("DEX files:     " + strconv.Itoa(r.DexFiles) + "\n")
	for _, abi := range r.ABIOrder {
		b.WriteString("Native libs:   " + abi + ": " + strconv.Itoa(r.Counts[abi]) + " (" + strings.Join(r.ABIs[abi], ", ") + ")\n")
	}
	apis := "nothing detected in native libs"
	if len(r.APIs) > 0 {
		apis = strings.Join(r.APIs, ", ")
	}
	deps := "nothing detected"
	if len(r.Deps) > 0 {
		deps = strings.Join(r.Deps, ", ")
	}
	b.WriteString("Graphics/audio: " + apis + "\n")
	b.WriteString("Depends on:    " + deps + "\n")
	b.WriteString("\nVerdict: " + r.Verdict + "\n")
	if has(r.Deps, "Google Play Services") || has(r.Deps, "Play Integrity") {
		b.WriteString("Note: needs Play Services/Integrity; a layer would need microG or similar, and integrity checks may reject it.\n")
	}
	return b.String()
}

func has(ss []string, want string) bool {
	for _, s := range ss {
		if s == want {
			return true
		}
	}
	return false
}

func eachZip(path string, fn func(name string, data []byte) error) error {
	r, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer r.Close()
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return err
		}
		if err := fn(f.Name, data); err != nil {
			return err
		}
	}
	return nil
}
