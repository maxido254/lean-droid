package app

import (
	"fmt"
	"math"
	"strings"
)

// Preset is a virtual-device size. RAM is megabytes.
type Preset struct {
	Name  string
	RAM   int
	Cores int
	W     int
	H     int
	DPI   int
}

var namedPresets = map[string]Preset{
	"lean":     {Name: "Lean", RAM: 3072, Cores: 3, W: 1280, H: 720, DPI: 240},
	"balanced": {Name: "Balanced", RAM: 4096, Cores: 4, W: 1600, H: 900, DPI: 280},
	"gaming":   {Name: "Gaming", RAM: 5120, Cores: 5, W: 1920, H: 1080, DPI: 320},
}

// roundHalfToEven matches PowerShell's [int] cast (MidpointRounding.ToEven).
func roundHalfToEven(f float64) int {
	if f < 0 {
		return -roundHalfToEven(-f)
	}
	i, frac := math.Modf(f)
	n := int(i)
	const eps = 1e-9
	if frac-0.5 > eps {
		return n + 1
	}
	if 0.5-frac > eps {
		return n
	}
	if n%2 != 0 {
		return n + 1
	}
	return n
}

// AutoPreset gives the guest about 30% of host RAM (3–8 GB)
// and about 60% of logical processors (2–8).
func AutoPreset(ramMB, threads int) Preset {
	ram := roundHalfToEven(float64(ramMB)*0.30/512) * 512
	if ram < 3072 {
		ram = 3072
	}
	if ram > 8192 {
		ram = 8192
	}
	cores := int(math.Floor(float64(threads) * 0.6))
	if cores < 2 {
		cores = 2
	}
	if cores > 8 {
		cores = 8
	}
	return Preset{Name: "Auto", RAM: ram, Cores: cores, W: 1920, H: 1080, DPI: 320}
}

// ResolvePreset picks a named preset or Auto. ramMB and threads are
// only used for Auto.
func ResolvePreset(name string, ramMB, threads int) (Preset, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "auto":
		return AutoPreset(ramMB, threads), nil
	case "lean", "balanced", "gaming":
		return namedPresets[strings.ToLower(strings.TrimSpace(name))], nil
	default:
		return Preset{}, fmt.Errorf("preset must be Lean, Balanced, Gaming or Auto")
	}
}
