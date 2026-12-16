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
	if a := EmulatorArgs(GPUSoftware); !hasPair(a, "-gpu", "swangle_indirect") {
		t.Errorf("software args = %v", a)
	}
}
