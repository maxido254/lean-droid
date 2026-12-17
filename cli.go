package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"leandroid/internal/app"
	"leandroid/internal/gui"
	"leandroid/internal/host"
	"leandroid/internal/inspect"
	"leandroid/internal/ui"
)

const usage = `LeanDroid - play Android games on Windows

Usage:
  LeanDroid                         open the graphical app
  LeanDroid doctor                  check this PC
  LeanDroid setup [--recreate]      one-time install (Java, Android SDK, virtual device)
  LeanDroid run [--preset P] [--gpu G]  start Android; P = auto | lean | balanced | gaming | smooth; G = auto | host | gles | angle | software
  LeanDroid install FILE            install .apk / .xapk / .apks / .apkm
  LeanDroid sync                    copy pictures, downloads etc. both ways between Android and the Desktop\LeanDroid folder
  LeanDroid inspect FILE... [--json]        what does this game need?
  LeanDroid inspect --package NAME [--json]  same, for a game installed in Android
  LeanDroid stop                    shut Android down
  LeanDroid wipe [--yes]            factory-reset the virtual device
  LeanDroid diagnostics             save a zip of logs on your Desktop (send it when asking for help)
  LeanDroid menu                    simple text menu
  LeanDroid version
`

func run(args []string) int {
	ui.Init()
	args = translateLegacy(args)
	cmd := "gui"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	} else if len(args) > 0 && (args[0] == "-h" || args[0] == "--help" || args[0] == "-version" || args[0] == "--version") {
		cmd, args = strings.TrimLeft(args[0], "-"), nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	a := app.New()

	var err error
	switch strings.ToLower(cmd) {
	case "gui":
		err = cmdGUI(ctx, a, args)
	case "menu":
		err = cmdMenu(ctx, a)
	case "doctor":
		err = cmdDoctor(ctx, a)
	case "setup":
		fs := newFlags("setup")
		recreate := fs.Bool("recreate", false, "delete and recreate the virtual device (loses games)")
		if _, err = parseInterspersed(fs, args); err == nil {
			err = a.Setup(ctx, *recreate)
		}
	case "run":
		err = cmdRun(ctx, a, args)
	case "install":
		fs := newFlags("install")
		var pos []string
		if pos, err = parseInterspersed(fs, args); err == nil {
			if len(pos) != 1 {
				err = errors.New("usage: LeanDroid install FILE")
			} else {
				err = a.Install(ctx, pos[0])
			}
		}
	case "sync":
		var res app.SyncResult
		if res, err = a.Sync(ctx); err == nil {
			ui.Okf("Synced %s: %d file(s) from Android, %d to Android.", app.SyncDir(), res.Pulled, res.Pushed)
		}
	case "inspect":
		err = cmdInspect(ctx, a, args)
	case "stop":
		err = a.Stop(ctx)
	case "wipe":
		fs := newFlags("wipe")
		yes := fs.Bool("yes", false, "skip the confirmation")
		if _, err = parseInterspersed(fs, args); err == nil {
			err = cmdWipe(ctx, a, *yes, bufio.NewReader(os.Stdin))
		}
	case "diagnostics":
		var path string
		if path, err = a.Diagnostics(ctx, host.DesktopDir(), version); err == nil {
			ui.Okf("Saved %s", path)
		}
	case "version":
		fmt.Println("LeanDroid", version)
	case "help", "h":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", cmd, usage)
		return 2
	}
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return 130
		}
		ui.Errorf("%v", err)
		return 1
	}
	return 0
}

func newFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func cmdGUI(ctx context.Context, a *app.App, args []string) error {
	fs := newFlags("gui")
	noOpen := fs.Bool("no-open", false, "start the server but do not open a window")
	if _, err := parseInterspersed(fs, args); err != nil {
		return err
	}
	s := gui.New(a, version)
	url, err := s.Listen()
	if err != nil {
		return err
	}
	if *noOpen {
		fmt.Println("LeanDroid is running at", url)
	} else {
		if err := os.MkdirAll(a.Paths.Root, 0o755); err != nil {
			return err
		}
		started := time.Now()
		win, err := gui.OpenWindow(url, filepath.Join(a.Paths.Root, "ui-profile"))
		if err != nil {
			return fmt.Errorf("could not open a window: %w (open %s yourself)", err, url)
		}
		if win != nil {
			// Closing the window quits the app. If the browser handed the
			// window to an already-running instance and exited at once, keep
			// serving; the app's Quit button still works.
			go func() {
				win.Wait()
				if time.Since(started) > 5*time.Second {
					s.Shutdown()
				}
			}()
		}
		host.HideOwnConsole()
	}
	// Keep Desktop\LeanDroid in step with Android's pictures, downloads etc.
	go a.SyncLoop(ctx)
	return s.Serve(ctx)
}

func cmdDoctor(ctx context.Context, a *app.App) error {
	bad := false
	for _, c := range a.Doctor(ctx) {
		switch c.Status {
		case "ok":
			ui.Okf("%-28s %s", c.Name, c.Detail)
		case "warn":
			ui.Warnf("%-28s %s", c.Name, c.Detail)
		case "fail":
			bad = true
			ui.Failf("%-28s %s", c.Name, c.Detail)
		default:
			ui.Infof("  ..   %-28s %s", c.Name, c.Detail)
		}
	}
	if bad {
		return errors.New("some checks failed; fix them and run doctor again")
	}
	return nil
}

func cmdRun(ctx context.Context, a *app.App, args []string) error {
	fs := newFlags("run")
	preset := fs.String("preset", "auto", "auto | lean | balanced | gaming | smooth")
	gpu := fs.String("gpu", "auto", "auto | host | gles | angle | software (try gles if a game crashes with a Vulkan error, angle if apps crash or the screen is black)")
	noWait := fs.Bool("no-wait", false, "return as soon as the emulator is launched")
	if _, err := parseInterspersed(fs, args); err != nil {
		return err
	}
	return a.RunWith(ctx, *preset, *gpu, !*noWait)
}

func cmdInspect(ctx context.Context, a *app.App, args []string) error {
	fs := newFlags("inspect")
	asJSON := fs.Bool("json", false, "machine-readable output")
	pkg := fs.String("package", "", "inspect a game installed in the emulator")
	files, err := parseInterspersed(fs, args)
	if err != nil {
		return err
	}
	var sum inspect.Summary
	switch {
	case *pkg != "":
		sum, err = a.InspectPackage(ctx, *pkg)
	case len(files) > 0:
		sum, err = app.InspectFiles(files)
	default:
		return errors.New("usage: LeanDroid inspect FILE... | --package NAME   (add --json for JSON)")
	}
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(sum)
	}
	fmt.Print(inspect.Text(sum))
	return nil
}

func cmdWipe(ctx context.Context, a *app.App, yes bool, in *bufio.Reader) error {
	if !yes {
		fmt.Print("This deletes ALL games and data in the virtual device. Type YES to continue: ")
		line, _ := in.ReadString('\n')
		if strings.TrimSpace(line) != "YES" {
			fmt.Println("Cancelled.")
			return nil
		}
	}
	return a.Wipe(ctx)
}

func cmdMenu(ctx context.Context, a *app.App) error {
	in := bufio.NewReader(os.Stdin)
	ask := func(p string) (string, bool) {
		fmt.Print(p)
		l, err := in.ReadString('\n')
		return strings.TrimSpace(strings.Trim(strings.TrimSpace(l), `"`)), err == nil || l != ""
	}
	for ctx.Err() == nil {
		ui.Headerf("\n=== LeanDroid %s ===", version)
		fmt.Println(" 1) Doctor (check my PC)\n 2) Setup (first time)\n 3) Run - Auto\n 4) Run - Gaming 1080p\n 5) Run - Lean\n 6) Install APK\n 7) Stop\n 8) Wipe device\n 9) Inspect an installed game\n 0) Exit")
		choice, ok := ask("Choose: ")
		if !ok {
			return nil
		}
		var err error
		switch choice {
		case "1":
			err = cmdDoctor(ctx, a)
		case "2":
			err = a.Setup(ctx, false)
		case "3":
			err = a.Run(ctx, "auto", true)
		case "4":
			err = a.Run(ctx, "gaming", true)
		case "5":
			err = a.Run(ctx, "lean", true)
		case "6":
			p, _ := ask("Path to .apk/.xapk: ")
			err = a.Install(ctx, p)
		case "7":
			err = a.Stop(ctx)
		case "8":
			err = cmdWipe(ctx, a, false, in)
		case "9":
			p, _ := ask("Package name (e.g. com.studio.game): ")
			var sum inspect.Summary
			if sum, err = a.InspectPackage(ctx, p); err == nil {
				fmt.Print(inspect.Text(sum))
			}
		case "0":
			return nil
		}
		if err != nil && !errors.Is(err, context.Canceled) {
			ui.Errorf("%v", err)
		}
	}
	return nil
}
