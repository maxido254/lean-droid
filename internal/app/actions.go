package app

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/maxido254/lean-droid/internal/inspect"
)

var errWindows = errors.New("this action runs on Windows. You can still inspect APKs: LeanDroid inspect game.apk")

// Main runs LeanDroid and returns an exit code.
func Main(args []string, in io.Reader, out, errOut io.Writer) int {
	if len(args) == 0 {
		args = []string{"leandroid"}
	}
	opt, err := Parse(args)
	if err != nil {
		fmt.Fprintf(errOut, "\nError: %s\n", err)
		return 1
	}
	if runtime.GOOS == "windows" && !isInspectBin(args[0]) && opt.Action != "help" && opt.Action != "version" && opt.Action != "inspect" {
		return launchGUI()
	}
	switch opt.Action {
	case "help":
		fmt.Fprint(out, Help())
		return 0
	case "version":
		fmt.Fprintf(out, "LeanDroid %s\n", Version)
		return 0
	case "inspect":
		return runInspect(opt, out, errOut)
	case "menu":
		if runtime.GOOS != "windows" {
			fmt.Fprintf(errOut, "\nError: %s\n", errWindows)
			return 1
		}
		return launchGUI()
	default:
		if runtime.GOOS != "windows" {
			fmt.Fprintf(errOut, "\nError: %s\n", errWindows)
			return 1
		}
		err := runHost(opt, in, out)
		if err != nil {
			fmt.Fprintf(errOut, "\nError: %s\n", err)
			return 1
		}
		return 0
	}
}

func runHost(opt Options, in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	read := func() (string, bool) {
		if !sc.Scan() {
			return "", false
		}
		return sc.Text(), true
	}
	switch opt.Action {
	case "doctor":
		return doctor(out)
	case "setup":
		return setup(out)
	case "run":
		return runEmulator(opt.Preset, out)
	case "install":
		return installAPK(opt.ApkPath, out)
	case "stop":
		return stopEmulator()
	case "wipe":
		return wipeDevice(read, out)
	default:
		return fmt.Errorf("unknown action %q", opt.Action)
	}
}

func runInspect(opt Options, out, errOut io.Writer) int {
	paths := opt.Files
	if opt.Package != "" {
		pulled, err := pullPackage(opt.Package)
		if err != nil {
			fmt.Fprintf(errOut, "\nError: %s\n", err)
			return 1
		}
		if len(pulled) > 0 {
			defer os.RemoveAll(filepath.Dir(pulled[0]))
		}
		paths = pulled
	}
	if len(paths) == 0 {
		fmt.Fprint(out, inspectUsage())
		return 1
	}
	if err := printInspect(paths, opt.JSON, out); err != nil {
		fmt.Fprintf(errOut, "error: cannot read APK (%s). Pass real .apk files.\n", err)
		return 2
	}
	return 0
}

func printInspect(paths []string, asJSON bool, out io.Writer) error {
	res, err := inspect.Inspect(paths)
	if err != nil {
		return err
	}
	if asJSON {
		buf, err := inspect.JSON(res, paths)
		if err != nil {
			return err
		}
		_, err = out.Write(buf)
		return err
	}
	_, err = io.WriteString(out, inspect.Human(res))
	return err
}

func installAPK(path string, out io.Writer) error {
	path = strings.TrimSpace(path)
	path = strings.Trim(path, `"`)
	if path == "" {
		return errors.New("provide an existing file with -ApkPath")
	}
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return errors.New("provide an existing file with -ApkPath")
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".xapk", ".apks", ".apkm":
		return errors.New("split/bundle packages (xapk/apks/apkm) are not supported directly. Install the game from the Play Store inside the emulator instead.")
	}
	return installWithAdb(path, out)
}

const menuBanner = `
=== LeanDroid ===
 1) Doctor (check my PC)
 2) Setup (first time)
 3) Run - Auto
 4) Run - Gaming 1080p
 5) Run - Lean
 6) Install APK
 7) Stop
 8) Wipe device
 9) Inspect an installed game
 0) Exit
`

func menu(in io.Reader, out, errOut io.Writer) int {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	read := func() (string, bool) {
		if !sc.Scan() {
			return "", false
		}
		return sc.Text(), true
	}
	for {
		fmt.Fprint(out, menuBanner)
		fmt.Fprint(out, "Choose: ")
		choice, ok := read()
		if !ok {
			return 0
		}
		var err error
		switch strings.TrimSpace(choice) {
		case "1":
			err = doctor(out)
		case "2":
			err = setup(out)
		case "3":
			err = runEmulator("auto", out)
		case "4":
			err = runEmulator("gaming", out)
		case "5":
			err = runEmulator("lean", out)
		case "6":
			fmt.Fprint(out, "Path to .apk: ")
			p, ok := read()
			if !ok {
				return 0
			}
			p = strings.TrimSpace(p)
			p = strings.Trim(p, `"`)
			err = installAPK(p, out)
		case "7":
			err = stopEmulator()
		case "8":
			err = wipeDevice(read, out)
		case "9":
			fmt.Fprint(out, "Package name (e.g. com.studio.game): ")
			p, ok := read()
			if !ok {
				return 0
			}
			paths, e := pullPackage(strings.TrimSpace(p))
			if e != nil {
				err = e
				break
			}
			err = printInspect(paths, false, out)
			if len(paths) > 0 {
				os.RemoveAll(filepath.Dir(paths[0]))
			}
		case "0":
			maybePause(read, out)
			return 0
		default:
			fmt.Fprintln(out, "Unknown choice.")
		}
		if err != nil {
			fmt.Fprintf(errOut, "\nError: %s\n", err)
		}
	}
}
