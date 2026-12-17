package app

import (
	"context"
	"strings"

	"leandroid/internal/env"
	"leandroid/internal/ui"
)

// landscapeTweaks are the adb shell commands that keep every app in landscape.
//
// LeanDroid's virtual screen is wider than it is tall, so Android starts in
// landscape. The catch is apps that ask for portrait: they would rotate the
// whole screen. Android 12L and newer can ignore those requests, so the screen
// stays landscape and a portrait-only app is shown centred instead.
var landscapeTweaks = [][]string{
	{"wm", "set-ignore-orientation-request", "true"},
	{"settings", "put", "system", "accelerometer_rotation", "0"},
	{"settings", "put", "system", "user_rotation", "0"},
}

// applyLandscape sends landscapeTweaks to the running emulator. It is best
// effort: a failure is reported but never stops Android from being usable.
func applyLandscape(ctx context.Context, adb env.Adb) {
	for _, c := range landscapeTweaks {
		out, err := adb.Run(ctx, append([]string{"shell"}, c...)...)
		if err != nil || strings.Contains(out, "Exception") || strings.Contains(out, "Unknown command") {
			ui.Warnf("Could not lock landscape mode (%s): %s", c[0], lastLine(out))
			return
		}
	}
	ui.Okf("Landscape mode is on for all apps.")
}
