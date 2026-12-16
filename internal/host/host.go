// Package host reports facts about the PC LeanDroid runs on.
package host

import "runtime"

// Specs describes the machine's CPU and memory.
type Specs struct {
	RAMMB   int // 0 if unknown
	Threads int
}

// Detect returns the host's RAM and logical processor count.
func Detect() Specs {
	return Specs{RAMMB: totalRAMMB(), Threads: runtime.NumCPU()}
}

// Tri is a yes/no/unknown answer.
type Tri int

const (
	Unknown Tri = iota
	Yes
	No
)

// VirtualizationEnabled reports whether CPU virtualization (VT-x / SVM) is
// switched on in firmware.
func VirtualizationEnabled() Tri { return virtualizationEnabled() }

// HypervisorPlatformEnabled reports whether the "Windows Hypervisor Platform"
// optional feature is installed.
func HypervisorPlatformEnabled() Tri { return hypervisorPlatform() }

// GPUs lists the display adapters' names.
func GPUs() []string { return gpus() }

// HideOwnConsole closes the console window if this process is the only one
// attached to it (i.e. the user double-clicked the exe), so the GUI is not
// accompanied by a black terminal. Running from an existing terminal keeps it.
func HideOwnConsole() { hideOwnConsole() }
