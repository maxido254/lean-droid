package app

import (
	"fmt"
	"path/filepath"
	"strings"
)

// Version is overridden at build time with -ldflags -X.
var Version = "dev"

// Options is a parsed command line.
type Options struct {
	Action  string
	Preset  string
	ApkPath string
	Package string
	JSON    bool
	Files   []string
}

const helpBody = `Play Android games on Windows with Google's emulator.

Double-click LeanDroid.exe for the menu, or:

  LeanDroid.exe doctor
  LeanDroid.exe setup
  LeanDroid.exe run --preset auto          Lean | Balanced | Gaming | Auto
  LeanDroid.exe install game.apk
  LeanDroid.exe inspect --package com.studio.game
  LeanDroid.exe inspect game.apk extra-split.apk --json
  LeanDroid.exe stop
  LeanDroid.exe wipe

The previous flags still work:
  LeanDroid.exe -Action Run -Preset Gaming
  LeanDroid.exe -Action Install -ApkPath game.apk
  LeanDroid.exe -Action Inspect -Package com.studio.game

apkinspect.exe is this same program. Pass it APK files, or drop them on it.
`

// Help is the full usage text.
func Help() string {
	return "LeanDroid " + Version + "\n\n" + helpBody
}

func inspectUsage() string {
	return "LeanDroid " + Version + `

Tell me what an Android game needs. Pass one or more APKs (base plus splits):

  LeanDroid.exe inspect game.apk
  LeanDroid.exe inspect base.apk split_config.arm64_v8a.apk --json
  LeanDroid.exe inspect --package com.studio.game

apkinspect.exe game.apk --json
`
}

// Parse reads argv, including argv[0].
func Parse(argv []string) (Options, error) {
	if len(argv) == 0 {
		return Options{Action: "menu", Preset: "auto"}, nil
	}
	args := argv[1:]
	for _, a := range args {
		switch a {
		case "-h", "--help", "-?", "/?":
			return Options{Action: "help"}, nil
		case "--version", "-version":
			return Options{Action: "version"}, nil
		}
	}

	opt := Options{Action: "menu", Preset: "auto"}
	inspectBin := isInspectBin(argv[0])
	if inspectBin {
		opt.Action = "inspect"
	}

	var positionals []string
	presetSet := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		key, val, has := splitKV(a)
		lk := strings.ToLower(key)
		switch lk {
		case "-action", "--action":
			v, ni, err := takeVal(args, i, val, has)
			if err != nil {
				return Options{}, err
			}
			i = ni
			opt.Action = normalizeAction(v)
		case "-preset", "--preset":
			v, ni, err := takeVal(args, i, val, has)
			if err != nil {
				return Options{}, err
			}
			i = ni
			opt.Preset = strings.ToLower(strings.TrimSpace(v))
			presetSet = true
		case "-apkpath", "--apk", "--apk-path":
			v, ni, err := takeVal(args, i, val, has)
			if err != nil {
				return Options{}, err
			}
			i = ni
			opt.ApkPath = v
		case "-package", "--package":
			v, ni, err := takeVal(args, i, val, has)
			if err != nil {
				return Options{}, err
			}
			i = ni
			opt.Package = strings.TrimSpace(v)
		case "--json", "-json":
			opt.JSON = true
		default:
			if strings.HasPrefix(a, "-") {
				return Options{}, fmt.Errorf("unknown flag %s", a)
			}
			positionals = append(positionals, a)
		}
	}

	if !inspectBin && opt.Action == "menu" && len(positionals) > 0 && !strings.HasPrefix(positionals[0], "-") {
		first := positionals[0]
		if looksLikeAPK(first) && len(positionals) == 1 && opt.ApkPath == "" && opt.Package == "" {
			opt.Action = "install"
			opt.ApkPath = first
			positionals = nil
		} else if isAction(first) {
			opt.Action = normalizeAction(first)
			positionals = positionals[1:]
		} else {
			return Options{}, fmt.Errorf("unknown action %q", first)
		}
	}

	if !isAction(opt.Action) && opt.Action != "help" && opt.Action != "version" {
		return Options{}, fmt.Errorf("unknown action %q", opt.Action)
	}
	if presetSet || opt.Action == "run" {
		if _, err := ResolvePreset(opt.Preset, 0, 0); err != nil {
			return Options{}, err
		}
	}
	if opt.Action == "install" && opt.ApkPath == "" && len(positionals) > 0 {
		opt.ApkPath = positionals[0]
		positionals = positionals[1:]
	}
	if opt.Action == "inspect" {
		opt.Files = append(opt.Files, positionals...)
	} else if len(positionals) > 0 {
		return Options{}, fmt.Errorf("unexpected argument %q", positionals[0])
	}
	return opt, nil
}

func isInspectBin(argv0 string) bool {
	base := strings.ToLower(filepath.Base(argv0))
	base = strings.TrimSuffix(base, ".exe")
	return base == "apkinspect"
}

func looksLikeAPK(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".apk", ".xapk", ".apks", ".apkm":
		return true
	default:
		return false
	}
}

func normalizeAction(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func isAction(s string) bool {
	switch normalizeAction(s) {
	case "menu", "doctor", "setup", "run", "install", "inspect", "stop", "wipe", "help", "version":
		return true
	default:
		return false
	}
}

func splitKV(a string) (key, val string, has bool) {
	if i := strings.IndexByte(a, '='); i > 0 && strings.HasPrefix(a, "-") {
		return a[:i], a[i+1:], true
	}
	return a, "", false
}

func takeVal(args []string, i int, inline string, hasInline bool) (string, int, error) {
	if hasInline {
		return inline, i, nil
	}
	if i+1 >= len(args) {
		return "", i, fmt.Errorf("flag %s needs a value", args[i])
	}
	return args[i+1], i + 1, nil
}
