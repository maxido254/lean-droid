package app

import "testing"

func TestGPUModes(t *testing.T) {
	auto, err := gpuModes("auto")
	if err != nil || len(auto) != 3 || auto[0] != "host" || auto[2] != "software" {
		t.Errorf("auto = %v %v", auto, err)
	}
	if one, err := gpuModes(" Angle "); err != nil || len(one) != 1 || one[0] != "angle" {
		t.Errorf("angle = %v %v", one, err)
	}
	if _, err := gpuModes("turbo"); err == nil {
		t.Error("unknown mode accepted")
	}
}
