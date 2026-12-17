// Package preset defines the emulator hardware profiles.
package preset

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Preset is a hardware profile for the virtual device.
type Preset struct {
	Name  string
	RAMMB int
	Cores int
	W, H  int
	DPI   int
}

// Names lists the selectable presets.
var Names = []string{"auto", "lean", "balanced", "gaming", "smooth"}

var fixed = map[string]Preset{
	"lean":     {"Lean", 3072, 3, 1280, 720, 240},
	"balanced": {"Balanced", 4096, 4, 1600, 900, 280},
	"gaming":   {"Gaming", 5120, 5, 1920, 1080, 320},
	// Plenty of RAM (some games refuse to start with less than ~4 GB) but a
	// small screen, so software rendering ("Safe" graphics) stays playable.
	"smooth": {"Smooth 720p", 5120, 4, 1280, 720, 240},
}

// Resolve returns the named preset. "auto" is sized to the host.
func Resolve(name string, hostRAMMB, hostThreads int) (Preset, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" || name == "auto" {
		return Auto(hostRAMMB, hostThreads), nil
	}
	p, ok := fixed[name]
	if !ok {
		return Preset{}, fmt.Errorf("unknown preset %q (choose: %s)", name, strings.Join(Names, ", "))
	}
	return p, nil
}

// Auto gives the guest about 30% of host RAM (3-8 GB, but never more than half
// the host's RAM) and about 40% of host threads (2-6; fewer, cooler cores suit laptops) at 1080p.
func Auto(hostRAMMB, hostThreads int) Preset {
	ram := int(math.Round(float64(hostRAMMB)*0.30/512)) * 512
	ram = clamp(ram, 3072, 8192)
	if half := hostRAMMB / 2 / 512 * 512; hostRAMMB > 0 && ram > half {
		ram = max(half, 2048)
	}
	cores := clamp(int(math.Floor(float64(hostThreads)*0.4)), 2, 6)
	return Preset{"Auto", ram, cores, 1920, 1080, 320}
}

func clamp(v, lo, hi int) int { return max(lo, min(hi, v)) }

// AVDSettings returns the config.ini keys that apply this preset plus the
// game-friendly defaults LeanDroid always uses.
func (p Preset) AVDSettings() map[string]string {
	return map[string]string{
		"hw.ramSize":             strconv.Itoa(p.RAMMB),
		"hw.cpu.ncore":           strconv.Itoa(p.Cores),
		"hw.lcd.width":           strconv.Itoa(p.W),
		"hw.lcd.height":          strconv.Itoa(p.H),
		"hw.lcd.density":         strconv.Itoa(p.DPI),
		"hw.gpu.enabled":         "yes",
		"hw.gpu.mode":            "host",
		"hw.keyboard":            "yes",
		"hw.audioInput":          "no",
		"hw.camera.back":         "none",
		"hw.camera.front":        "none",
		"showDeviceFrame":        "no",
		"fastboot.forceColdBoot": "no",
		"vm.heapSize":            "512",
	}
}

func (p Preset) String() string {
	return fmt.Sprintf("%s: %d MB RAM, %d cores, %dx%d", p.Name, p.RAMMB, p.Cores, p.W, p.H)
}
