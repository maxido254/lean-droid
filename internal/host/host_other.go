//go:build !windows

package host

// LeanDroid targets Windows. These stubs let the code build and test on other
// systems, where nothing can be detected.
func totalRAMMB() int            { return 0 }
func virtualizationEnabled() Tri { return Unknown }
func hypervisorPlatform() Tri    { return Unknown }
func gpus() []string             { return nil }

func hideOwnConsole() {}
