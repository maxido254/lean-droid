package main

import (
	"flag"
	"strings"
)

// parseInterspersed parses flags that may appear before, between or after
// positional arguments ("inspect game.apk --json"), which flag.Parse alone
// does not allow. It returns the positional arguments.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			return pos, nil
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
}

// translateLegacy converts the old PowerShell-style arguments
// ("-Action Run -Preset Gaming -ApkPath x -Package y") to subcommands, so
// existing shortcuts and scripts keep working.
func translateLegacy(args []string) []string {
	isLegacy := false
	for _, a := range args {
		if strings.EqualFold(a, "-Action") {
			isLegacy = true
		}
	}
	if !isLegacy {
		return args
	}
	vals := map[string]string{}
	for i := 0; i+1 < len(args); i++ {
		switch k := strings.ToLower(args[i]); k {
		case "-action", "-preset", "-apkpath", "-package":
			vals[k] = args[i+1]
			i++
		}
	}
	action := strings.ToLower(vals["-action"])
	switch action {
	case "menu":
		return []string{"menu"}
	case "run":
		out := []string{"run"}
		if p := vals["-preset"]; p != "" {
			out = append(out, "--preset", p)
		}
		return out
	case "install":
		return []string{"install", vals["-apkpath"]}
	case "inspect":
		return []string{"inspect", "--package", vals["-package"]}
	default:
		return []string{action}
	}
}
