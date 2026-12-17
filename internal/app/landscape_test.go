package app

import (
	"strings"
	"testing"
)

func TestLandscapeTweaksIgnoreOrientationRequests(t *testing.T) {
	var ignore, noAuto bool
	for _, c := range landscapeTweaks {
		switch strings.Join(c, " ") {
		case "wm set-ignore-orientation-request true":
			ignore = true
		case "settings put system accelerometer_rotation 0":
			noAuto = true
		}
	}
	if !ignore || !noAuto {
		t.Errorf("tweaks missing: ignore=%v noAutoRotate=%v in %v", ignore, noAuto, landscapeTweaks)
	}
}
