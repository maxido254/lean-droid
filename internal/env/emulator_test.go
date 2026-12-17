package env

import "testing"

func hasPair(args []string, k, v string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == k && args[i+1] == v {
			return true
		}
	}
	return false
}

func TestEmulatorArgsGPUModes(t *testing.T) {
	if a := EmulatorArgs(GPUHost); !hasPair(a, "-gpu", "host") || !hasPair(a, "-feature", "WindowsHypervisorPlatform,Vulkan") {
		t.Errorf("host args = %v", a)
	}
	if a := EmulatorArgs(GPUAngle); !hasPair(a, "-gpu", "angle_indirect") || !hasPair(a, "-feature", "WindowsHypervisorPlatform") {
		t.Errorf("angle args = %v", a)
	}
	if a := EmulatorArgs(GPUSoftware); !hasPair(a, "-gpu", "swangle_indirect") || !hasPair(a, "-feature", "WindowsHypervisorPlatform,Vulkan") {
		t.Errorf("software args = %v", a)
	}
}

func TestEmulatorArgsGLESHidesVulkan(t *testing.T) {
	a := EmulatorArgs(GPUGLES)
	if !hasPair(a, "-gpu", "host") || !hasPair(a, "-feature", "WindowsHypervisorPlatform,-Vulkan") {
		t.Errorf("gles args = %v", a)
	}
	for _, x := range a {
		if x == "WindowsHypervisorPlatform,Vulkan" {
			t.Error("gles mode must not enable Vulkan")
		}
	}
}

func TestEmulatorArgsNeverSaveSnapshots(t *testing.T) {
	for _, g := range []string{GPUHost, GPUGLES, GPUAngle, GPUSoftware} {
		found := false
		for _, a := range EmulatorArgs(g) {
			if a == "-no-snapshot" {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: missing -no-snapshot (slow, 'frozen' shutdown)", g)
		}
	}
}
