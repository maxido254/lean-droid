// Package app is LeanDroid's engine. The command line and the GUI both drive
// the emulator through this package.
package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"leandroid/internal/env"
	"leandroid/internal/host"
	"leandroid/internal/ini"
	"leandroid/internal/inspect"
	"leandroid/internal/preset"
	"leandroid/internal/ui"
)

const cmdlineToolsURL = "https://dl.google.com/android/repository/commandlinetools-win-11076708_latest.zip"

// App holds the install location.
type App struct {
	Paths env.Paths
}

// New returns an App using the default install location.
func New() *App { return &App{Paths: env.DefaultPaths()} }

// Check is one line of the health report.
type Check struct {
	Name   string `json:"name"`
	Status string `json:"status"` // ok | warn | fail | info
	Detail string `json:"detail"`
}

// Status is a cheap snapshot used by the GUI.
type Status struct {
	SDK     bool `json:"sdk"`
	AVD     bool `json:"avd"`
	Running bool `json:"running"`
	Booted  bool `json:"booted"`
}

// Installed reports whether Setup has completed.
func (s Status) Installed() bool { return s.SDK && s.AVD }

func (a *App) adb() env.Adb { return a.Paths.ADB() }

// Status returns a quick snapshot of the install and the emulator.
func (a *App) Status(ctx context.Context) Status {
	s := Status{
		SDK: env.Exists(a.Paths.Emulator()) && env.Exists(a.Paths.Adb()),
		AVD: env.Exists(a.Paths.AVDConfig()),
	}
	if s.SDK {
		cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		adb := a.adb()
		if d, ok := adb.Emulator(cctx); ok {
			s.Running = true
			if d.State == "device" {
				out, err := adb.Run(cctx, "shell", "getprop", "sys.boot_completed")
				s.Booted = err == nil && out == "1"
			}
		}
	}
	return s
}

// Doctor checks the PC and the install.
func (a *App) Doctor(ctx context.Context) []Check {
	var cs []Check
	add := func(name, status, detail string) { cs = append(cs, Check{name, status, detail}) }

	h := host.Detect()
	if h.RAMMB > 0 {
		add("This PC", "info", fmt.Sprintf("%d threads, %.1f GB RAM", h.Threads, float64(h.RAMMB)/1024))
	} else {
		add("This PC", "info", fmt.Sprintf("%d threads", h.Threads))
	}
	if runtime.GOOS == "windows" {
		switch host.VirtualizationEnabled() {
		case host.Yes:
			add("CPU virtualization", "ok", "enabled in BIOS/UEFI")
		case host.No:
			add("CPU virtualization", "warn", "reported off. Enable SVM / VT-x in BIOS/UEFI (this can also read 'off' while Windows' hypervisor is active; the acceleration test below is authoritative)")
		}
		switch host.HypervisorPlatformEnabled() {
		case host.Yes:
			add("Windows Hypervisor Platform", "ok", "installed")
		case host.No:
			add("Windows Hypervisor Platform", "fail", "not installed. Turn on 'Windows Hypervisor Platform' in Windows Features, then restart")
		}
	}
	if env.Exists(a.Paths.Emulator()) {
		msg, ok := a.Paths.AccelCheck(ctx)
		st := "ok"
		if !ok {
			st = "fail"
		}
		add("Emulator acceleration", st, orElse(msg, "no message from emulator"))
	} else {
		add("Emulator acceleration", "info", "tested after Setup")
	}
	if a.Paths.FindJava(ctx) != "" {
		add("Java 17+", "ok", "found")
	} else {
		add("Java 17+", "info", "not found. Setup downloads a private copy")
	}
	if env.Exists(a.Paths.Emulator()) && env.Exists(a.Paths.Adb()) {
		add("Android SDK", "ok", a.Paths.SDK())
	} else {
		add("Android SDK", "info", "not installed. Run Setup")
	}
	if env.Exists(a.Paths.AVDConfig()) {
		add("Virtual device", "ok", env.AVDName)
	} else {
		add("Virtual device", "info", "not created. Run Setup")
	}
	if g := host.GPUs(); len(g) > 0 {
		st := "ok"
		detail := strings.Join(g, ", ")
		for _, n := range g {
			if strings.Contains(n, "Microsoft Basic") {
				st, detail = "fail", detail+" - no real GPU driver; install your GPU driver or games will be unplayable"
			}
		}
		add("Graphics", st, detail)
	}
	return cs
}

func orElse(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

// Setup installs Java (if needed), the Android SDK pieces and the virtual
// device. It is safe to re-run: an existing device (and its games) is kept
// unless recreate is true.
func (a *App) Setup(ctx context.Context, recreate bool) error {
	p := a.Paths
	if err := os.MkdirAll(p.Root, 0o755); err != nil {
		return err
	}
	ui.Stepf("Checking Java")
	java := p.FindJava(ctx)
	if java == "" {
		ui.Infof("Java %d+ not found; downloading a private copy (no admin rights needed).", env.MinJava)
		var err error
		if java, err = p.InstallJDK(ctx); err != nil {
			return err
		}
	}
	ui.Okf("Java ready")

	if err := os.MkdirAll(p.AVDHome(), 0o755); err != nil {
		return err
	}
	if !env.Exists(p.SDKManager()) {
		ui.Stepf("Downloading Android command-line tools")
		zipPath := filepath.Join(p.Root, "cmdline.zip")
		tmp := filepath.Join(p.Root, "tmp")
		os.RemoveAll(tmp)
		if err := env.Download(ctx, cmdlineToolsURL, zipPath, "Command-line tools"); err != nil {
			return err
		}
		if err := env.Unzip(zipPath, tmp); err != nil {
			return fmt.Errorf("unpack command-line tools: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(p.CmdlineTools()), 0o755); err != nil {
			return err
		}
		os.RemoveAll(p.CmdlineTools())
		if err := os.Rename(filepath.Join(tmp, "cmdline-tools"), p.CmdlineTools()); err != nil {
			return err
		}
		os.Remove(zipPath)
		os.RemoveAll(tmp)
	}

	environ := p.Environ(java)
	yes := strings.Repeat("y\n", 60)
	ui.Stepf("Accepting licences")
	if err := env.Tool(ctx, environ, yes, p.SDKManager(), "--sdk_root="+p.SDK(), "--licenses"); err != nil {
		return err
	}
	ui.Stepf("Installing emulator, platform tools and Android 14 image (about 2-3 GB)")
	if err := env.Tool(ctx, environ, yes, p.SDKManager(), "--sdk_root="+p.SDK(), "emulator", "platform-tools", env.SystemImage); err != nil {
		return err
	}

	if env.Exists(p.AVDConfig()) && !recreate {
		ui.Okf("Virtual device already exists; keeping it and its games")
	} else {
		ui.Stepf("Creating virtual device")
		if err := env.Tool(ctx, environ, "no\n", p.AVDManager(), "create", "avd", "-n", env.AVDName, "-k", env.SystemImage, "-d", "pixel_6", "--force"); err != nil {
			return err
		}
		if !env.Exists(p.AVDConfig()) {
			return fmt.Errorf("device was not created (missing %s)", p.AVDConfig())
		}
		// Big data partition: AAA mobile games are often 5-10+ GB each.
		if err := ini.Update(p.AVDConfig(), map[string]string{"disk.dataPartition.size": "32G"}); err != nil {
			return err
		}
	}
	ui.Okf("Setup complete. Make sure virtualization is on in BIOS and 'Windows Hypervisor Platform' is enabled.")
	return nil
}

// Run applies a preset and starts the emulator, choosing the graphics mode
// automatically. See RunWith.
func (a *App) Run(ctx context.Context, presetName string, wait bool) error {
	return a.RunWith(ctx, presetName, "auto", wait)
}

// RunWith applies a preset and starts the emulator. gpu is "auto", "host",
// "gles", "angle" or "software" (see env.GPUHost). With "auto" and wait, a start-up
// that crashes is retried with the next more compatible graphics mode.
// With wait it blocks until Android has booted and then trims UI animations.
func (a *App) RunWith(ctx context.Context, presetName, gpu string, wait bool) error {
	p := a.Paths
	if !env.Exists(p.AVDConfig()) || !env.Exists(p.Emulator()) {
		return errors.New("LeanDroid is not set up yet. Run Setup first")
	}
	adb := a.adb()
	if adb.Running(ctx) {
		ui.Warnf("The emulator is already running. Stop it first to change presets.")
		return nil
	}
	h := host.Detect()
	pr, err := preset.Resolve(presetName, h.RAMMB, h.Threads)
	if err != nil {
		return err
	}
	modes, err := gpuModes(gpu)
	if err != nil {
		return err
	}
	if !wait {
		modes = modes[:1] // cannot tell whether it crashed, so no retries
	}
	if err := ini.Update(p.AVDConfig(), pr.AVDSettings()); err != nil {
		return err
	}
	for i, mode := range modes {
		_, exited, err := p.StartEmulator("", mode)
		if err != nil {
			return fmt.Errorf("could not start the emulator: %w", err)
		}
		ui.Infof("Started %s (graphics: %s).", pr, mode)
		if !wait {
			return nil
		}
		ui.Infof("Waiting for Android to boot (first boot can take a few minutes)...")
		died := func() bool {
			select {
			case <-exited:
				return true
			default:
				return false
			}
		}
		if adb.WaitBoot(ctx, 6*time.Minute, nil, died) {
			// Kill UI animations: snappier menus, less GPU/CPU overhead.
			for _, s := range []string{"window_animation_scale", "transition_animation_scale", "animator_duration_scale"} {
				adb.Run(ctx, "shell", "settings", "put", "global", s, "0")
			}
			applyLandscape(ctx, adb)
			ui.Okf("Ready.")
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if died() {
			if i < len(modes)-1 {
				ui.Warnf("The emulator closed during start-up with graphics mode %q. Trying %q...", mode, modes[i+1])
				continue
			}
			return fmt.Errorf("the emulator closed during start-up. Run Doctor. Last log lines:\n%s", p.LogTail(12))
		}
		return errors.New("the emulator did not finish booting in time (see emulator.log)")
	}
	return nil
}

// gpuModes returns the graphics modes to try, in order.
func gpuModes(gpu string) ([]string, error) {
	switch strings.ToLower(strings.TrimSpace(gpu)) {
	case "", "auto":
		return []string{env.GPUHost, env.GPUAngle, env.GPUSoftware}, nil
	case env.GPUHost, env.GPUGLES, env.GPUAngle, env.GPUSoftware:
		return []string{strings.ToLower(strings.TrimSpace(gpu))}, nil
	}
	return nil, fmt.Errorf("unknown graphics mode %q (choose: auto, host, gles, angle, software)", gpu)
}

// Stop shuts the emulator down.
func (a *App) Stop(ctx context.Context) error {
	adb := a.adb()
	if !env.Exists(adb.Path) {
		return errors.New("not set up")
	}
	if _, ok := adb.Emulator(ctx); !ok {
		ui.Infof("The emulator is not running.")
		return nil
	}
	if err := adb.Kill(ctx); err != nil {
		ui.Warnf("Asking Android to shut down did not work (%v).", err)
	} else if adb.WaitGone(ctx, 25*time.Second) {
		ui.Okf("Stopped.")
		return nil
	} else {
		ui.Warnf("Android did not shut down in time.")
	}
	// The emulator is stuck: end it and everything it started.
	ui.Infof("Forcing the emulator to close...")
	if err := a.Paths.ForceKill(); err != nil {
		return fmt.Errorf("could not force the emulator to close: %w. Close its window or end emulator.exe in Task Manager", err)
	}
	if !adb.WaitGone(ctx, 15*time.Second) {
		return errors.New("the emulator is still running. End emulator.exe in Task Manager")
	}
	ui.Okf("Stopped (forced).")
	return nil
}

// Wipe factory-resets the virtual device (deletes all games and data).
func (a *App) Wipe(ctx context.Context) error {
	if env.Exists(a.Paths.Adb()) {
		if err := a.Stop(ctx); err != nil {
			return err
		}
	}
	dir := a.Paths.AVDDir()
	matches, _ := filepath.Glob(filepath.Join(dir, "userdata-qemu.img*"))
	for _, m := range matches {
		if err := os.Remove(m); err != nil {
			return fmt.Errorf("could not delete %s (is the emulator still closing?): %w", filepath.Base(m), err)
		}
	}
	os.RemoveAll(filepath.Join(dir, "snapshots"))
	ui.Okf("Device reset. It cold-boots on the next start.")
	return nil
}

func (a *App) needRunning(ctx context.Context) (env.Adb, error) {
	adb := a.adb()
	if !env.Exists(adb.Path) {
		return adb, errors.New("LeanDroid is not set up yet")
	}
	if !adb.Running(ctx) {
		return adb, errors.New("the emulator is not running. Start it first")
	}
	return adb, nil
}

// Install installs an .apk, or an .xapk/.apks/.apkm bundle (with OBB files).
func (a *App) Install(ctx context.Context, file string) error {
	if !env.Exists(file) {
		return fmt.Errorf("file not found: %s", file)
	}
	adb, err := a.needRunning(ctx)
	if err != nil {
		return err
	}
	apks := []string{file}
	var obbs []OBB
	switch {
	case IsBundle(file):
		tmp, err := os.MkdirTemp("", "leandroid-bundle-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		ui.Stepf("Unpacking %s", filepath.Base(file))
		b, err := ExtractBundle(file, tmp)
		if err != nil {
			return err
		}
		apks, obbs = b.APKs, b.OBBs
	case strings.ToLower(filepath.Ext(file)) != ".apk":
		return errors.New("choose an .apk, .xapk, .apks or .apkm file")
	}
	ui.Stepf("Installing %d package file(s)", len(apks))
	args := []string{"install", "-r", "-g"}
	if len(apks) > 1 {
		args = []string{"install-multiple", "-r", "-g"}
	}
	out, err := adb.Run(ctx, append(args, apks...)...)
	ui.Infof("%s", out)
	if err != nil || !strings.Contains(out, "Success") {
		return fmt.Errorf("adb could not install it: %s", lastLine(out))
	}
	for _, o := range obbs {
		ui.Stepf("Copying expansion file %s", path.Base(o.Remote))
		adb.Run(ctx, "shell", "mkdir", "-p", path.Dir(o.Remote))
		if out, err := adb.Run(ctx, "push", o.Local, o.Remote); err != nil {
			return fmt.Errorf("could not copy expansion file: %s", lastLine(out))
		}
	}
	ui.Okf("Installed.")
	return nil
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndex(s, "\n"); i >= 0 {
		return strings.TrimSpace(s[i+1:])
	}
	return s
}

// Pkg is an installed third-party app.
type Pkg struct {
	Package string `json:"package"`
	Name    string `json:"name"`
}

// Packages lists apps installed by the user (games), newest naming first.
func (a *App) Packages(ctx context.Context) ([]Pkg, error) {
	adb, err := a.needRunning(ctx)
	if err != nil {
		return nil, err
	}
	out, err := adb.Run(ctx, "shell", "pm", "list", "packages", "-3")
	if err != nil {
		return nil, fmt.Errorf("could not list apps: %s", lastLine(out))
	}
	return ParsePackageList(out), nil
}

// ParsePackageList parses `pm list packages` output into friendly entries.
func ParsePackageList(out string) []Pkg {
	known := map[string]string{}
	for _, g := range Catalog {
		known[g.Package] = g.Name
	}
	var pkgs []Pkg
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		name, ok := strings.CutPrefix(strings.TrimSpace(line), "package:")
		if !ok || !ValidPackage(name) {
			continue
		}
		pretty, ok := known[name]
		if !ok {
			pretty = name[strings.LastIndex(name, ".")+1:]
		}
		pkgs = append(pkgs, Pkg{name, pretty})
	}
	sort.Slice(pkgs, func(i, j int) bool { return strings.ToLower(pkgs[i].Name) < strings.ToLower(pkgs[j].Name) })
	return pkgs
}

// Launch starts an installed app.
func (a *App) Launch(ctx context.Context, pkg string) error {
	if !ValidPackage(pkg) {
		return errors.New("invalid package name")
	}
	adb, err := a.needRunning(ctx)
	if err != nil {
		return err
	}
	out, err := adb.Run(ctx, "shell", "monkey", "-p", pkg, "-c", "android.intent.category.LAUNCHER", "1")
	if err != nil || strings.Contains(out, "No activities found") {
		return fmt.Errorf("could not start %s", pkg)
	}
	return nil
}

// Uninstall removes an app.
func (a *App) Uninstall(ctx context.Context, pkg string) error {
	if !ValidPackage(pkg) {
		return errors.New("invalid package name")
	}
	adb, err := a.needRunning(ctx)
	if err != nil {
		return err
	}
	if out, err := adb.Run(ctx, "uninstall", pkg); err != nil || !strings.Contains(out, "Success") {
		return fmt.Errorf("could not uninstall: %s", lastLine(out))
	}
	return nil
}

// OpenStore opens the emulator's Google Play Store: on a game's page when pkg
// is given, on search results when query is given, else on the home page.
func (a *App) OpenStore(ctx context.Context, pkg, query string) error {
	adb, err := a.needRunning(ctx)
	if err != nil {
		return err
	}
	var cmd string
	switch {
	case pkg != "":
		if !ValidPackage(pkg) {
			return errors.New("invalid package name")
		}
		cmd = "am start -a android.intent.action.VIEW -p com.android.vending -d 'market://details?id=" + pkg + "'"
	case strings.TrimSpace(query) != "":
		cmd = "am start -a android.intent.action.VIEW -p com.android.vending -d 'market://search?c=apps&q=" + QueryEscape(query) + "'"
	default:
		cmd = "monkey -p com.android.vending -c android.intent.category.LAUNCHER 1"
	}
	if out, err := adb.Run(ctx, "shell", cmd); err != nil || strings.Contains(out, "Error") {
		return fmt.Errorf("could not open the Play Store: %s", lastLine(out))
	}
	return nil
}

// QueryEscape percent-encodes everything except unreserved characters, so the
// result is safe inside a single-quoted shell string.
func QueryEscape(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for _, c := range []byte(strings.TrimSpace(s)) {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_', c == '.', c == '~':
			b.WriteByte(c)
		default:
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		}
	}
	return b.String()
}

// InspectFiles inspects local APK files.
func InspectFiles(files []string) (inspect.Summary, error) {
	rep, err := inspect.APKs(files)
	if err != nil {
		return inspect.Summary{}, err
	}
	return inspect.Summarize(files, rep), nil
}

// InspectPackage pulls an installed app's APKs from the emulator and inspects them.
func (a *App) InspectPackage(ctx context.Context, pkg string) (inspect.Summary, error) {
	if !ValidPackage(pkg) {
		return inspect.Summary{}, errors.New("invalid package name")
	}
	adb, err := a.needRunning(ctx)
	if err != nil {
		return inspect.Summary{}, err
	}
	out, _ := adb.Run(ctx, "shell", "pm", "path", pkg)
	remote := env.ParsePackagePaths(out)
	if len(remote) == 0 {
		return inspect.Summary{}, fmt.Errorf("package %q is not installed in the emulator", pkg)
	}
	tmp, err := os.MkdirTemp("", "leandroid-inspect-")
	if err != nil {
		return inspect.Summary{}, err
	}
	defer os.RemoveAll(tmp)
	var local []string
	for i, r := range remote {
		dest := filepath.Join(tmp, fmt.Sprintf("%02d_%s", i, path.Base(r)))
		if o, err := adb.Run(ctx, "pull", r, dest); err != nil {
			return inspect.Summary{}, fmt.Errorf("could not copy %s: %s", path.Base(r), lastLine(o))
		}
		local = append(local, dest)
	}
	s, err := InspectFiles(local)
	s.Files = []string{pkg}
	return s, err
}
