//go:build windows

package app

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	avdName  = "LeanDroid"
	imagePkg = "system-images;android-34;google_apis_playstore;x86_64"
	toolsURL = "https://dl.google.com/android/repository/commandlinetools-win-11076708_latest.zip"

	createNewConsole      = 0x00000010
	createNewProcessGroup = 0x00000200
)

const doctorScript = `
$ErrorActionPreference = 'Stop'
try {
  $p = Get-CimInstance Win32_Processor | Select-Object -First 1
  if ($null -eq $p -or $null -eq $p.VirtualizationFirmwareEnabled) { 'virt=unknown' }
  elseif ($p.VirtualizationFirmwareEnabled) { 'virt=yes' }
  else { 'virt=no' }
} catch { 'virt=unknown' }
try {
  $f = Get-WindowsOptionalFeature -Online -FeatureName HypervisorPlatform
  if ($f.State -eq 'Enabled') { 'whp=yes' } else { 'whp=no' }
} catch { 'whp=unknown' }
try {
  $names = @(Get-CimInstance Win32_VideoController | ForEach-Object { $_.Name })
  'gpu=' + ($names -join ', ')
} catch { 'gpu=' }
`

var (
	kernel32                  = syscall.NewLazyDLL("kernel32.dll")
	procGlobalMemoryStatusEx  = kernel32.NewProc("GlobalMemoryStatusEx")
	procGetConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
)

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

func installRoots() (root, sdk, avdHome string) {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		local = filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Local")
	}
	root = filepath.Join(local, "LeanDroid")
	sdk = filepath.Join(root, "sdk")
	avdHome = filepath.Join(root, "avd")
	return
}

func baseEnv() []string {
	_, sdk, avdHome := installRoots()
	drop := map[string]bool{
		"ANDROID_SDK_ROOT": true,
		"ANDROID_HOME":     true,
		"ANDROID_AVD_HOME": true,
	}
	var env []string
	for _, e := range os.Environ() {
		k, _, _ := strings.Cut(e, "=")
		if drop[strings.ToUpper(k)] {
			continue
		}
		env = append(env, e)
	}
	return append(env,
		"ANDROID_SDK_ROOT="+sdk,
		"ANDROID_HOME="+sdk,
		"ANDROID_AVD_HOME="+avdHome,
	)
}

func adbPath() (string, error) {
	_, sdk, _ := installRoots()
	adb := filepath.Join(sdk, "platform-tools", "adb.exe")
	if _, err := os.Stat(adb); err != nil {
		return "", errors.New("Run Setup first.")
	}
	return adb, nil
}

func totalRAMMB() (int, error) {
	var m memoryStatusEx
	m.Length = uint32(unsafe.Sizeof(m))
	r, _, e := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m)))
	if r == 0 {
		if e != nil && e != syscall.Errno(0) {
			return 0, e
		}
		return 0, errors.New("GlobalMemoryStatusEx failed")
	}
	return int(m.TotalPhys / (1024 * 1024)), nil
}

func hostSpecs() (ramMB, threads int, err error) {
	ramMB, err = totalRAMMB()
	if err != nil {
		return 0, 0, err
	}
	return ramMB, runtime.NumCPU(), nil
}

func ownConsole() bool {
	var ids [32]uint32
	n, _, _ := procGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&ids[0])), uintptr(len(ids)))
	return n == 1
}

func maybePause(read func() (string, bool), out io.Writer) {
	if !ownConsole() {
		return
	}
	fmt.Fprint(out, "\nPress Enter to close...")
	read()
}

func doctor(out io.Writer) error {
	ram, threads, err := hostSpecs()
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Host: %d threads, %.1f GB RAM\n", threads, float64(ram)/1024)

	virt, whp, gpu := "unknown", "unknown", ""
	ps := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "-")
	ps.Stdin = strings.NewReader(doctorScript)
	ps.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if raw, err := ps.Output(); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			line = strings.TrimSpace(line)
			switch {
			case strings.HasPrefix(line, "virt="):
				virt = strings.TrimPrefix(line, "virt=")
			case strings.HasPrefix(line, "whp="):
				whp = strings.TrimPrefix(line, "whp=")
			case strings.HasPrefix(line, "gpu="):
				gpu = strings.TrimPrefix(line, "gpu=")
			}
		}
	}

	fmt.Fprintf(out, "CPU virtualization (SVM/VT-x) in BIOS : %s\n", virtLabel(virt))
	fmt.Fprintf(out, "Windows Hypervisor Platform           : %s\n", whpLabel(whp))
	fmt.Fprintf(out, "Java                                  : %s\n", javaLabel())
	fmt.Fprintf(out, "Android SDK / emulator                : %s\n", sdkLabel())
	fmt.Fprintf(out, "GPU(s)                                : %s\n", gpu)
	if strings.Contains(strings.ToLower(gpu), "microsoft basic") {
		fmt.Fprintln(out, "WARNING: No real GPU driver detected - install your GPU driver or games will be unplayable.")
	}
	return nil
}

func virtLabel(v string) string {
	switch v {
	case "yes":
		return "OK"
	case "no":
		return "OFF - enable it in BIOS"
	default:
		return "unknown"
	}
}

func whpLabel(v string) string {
	switch v {
	case "yes":
		return "OK"
	case "no":
		return "OFF - enable in Windows Features"
	default:
		return "unknown (run as admin to check)"
	}
}

func haveJava() bool {
	_, err := exec.LookPath("java")
	return err == nil
}

func javaLabel() string {
	if haveJava() {
		return "OK"
	}
	return "missing (Setup installs it)"
}

func sdkLabel() string {
	_, sdk, _ := installRoots()
	if _, err := os.Stat(filepath.Join(sdk, "emulator", "emulator.exe")); err == nil {
		return "OK"
	}
	return "not installed (run Setup)"
}

func refreshPath() {
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		`[Environment]::GetEnvironmentVariable('Path','Machine') + ';' + [Environment]::GetEnvironmentVariable('Path','User')`)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	b, err := cmd.Output()
	if err != nil {
		return
	}
	p := strings.TrimSpace(string(b))
	if p != "" {
		_ = os.Setenv("PATH", p)
	}
}

func setup(out io.Writer) error {
	if !haveJava() {
		if _, err := exec.LookPath("winget"); err == nil {
			fmt.Fprintln(out, "Installing Java 17 via winget...")
			cmd := exec.Command("winget", "install", "--id", "Microsoft.OpenJDK.17", "-e",
				"--accept-package-agreements", "--accept-source-agreements")
			cmd.Stdout = out
			cmd.Stderr = out
			_ = cmd.Run()
			refreshPath()
		}
		if !haveJava() {
			return errors.New("Java 17+ is required. Run: winget install Microsoft.OpenJDK.17   then reopen LeanDroid.")
		}
	}

	root, sdk, avdHome := installRoots()
	if err := os.MkdirAll(sdk, 0755); err != nil {
		return err
	}
	if err := os.MkdirAll(avdHome, 0755); err != nil {
		return err
	}

	sdkmanager := filepath.Join(sdk, "cmdline-tools", "latest", "bin", "sdkmanager.bat")
	if _, err := os.Stat(sdkmanager); err != nil {
		if err := fetchCmdlineTools(root, sdk, out); err != nil {
			return err
		}
	}

	env := baseEnv()
	y := strings.NewReader(strings.Repeat("y\n", 30))
	if err := runBatch(out, y, env, sdkmanager, "--sdk_root="+sdk, "--licenses"); err != nil {
		return fmt.Errorf("sdkmanager --licenses: %w", err)
	}
	if err := runBatch(out, nil, env, sdkmanager, "--sdk_root="+sdk, "emulator", "platform-tools", imagePkg); err != nil {
		return fmt.Errorf("sdkmanager packages: %w", err)
	}
	avdmanager := filepath.Join(sdk, "cmdline-tools", "latest", "bin", "avdmanager.bat")
	if err := runBatch(out, strings.NewReader("no\n"), env, avdmanager,
		"create", "avd", "-n", avdName, "-k", imagePkg, "-d", "pixel_6", "--force"); err != nil {
		return fmt.Errorf("avdmanager: %w", err)
	}

	ini := filepath.Join(avdHome, avdName+".avd", "config.ini")
	if _, err := os.Stat(ini); err != nil {
		return errors.New("avdmanager did not create the virtual device")
	}
	if err := SetIni(ini, map[string]string{"disk.dataPartition.size": "32G"}); err != nil {
		return err
	}
	fmt.Fprintln(out, "\nSetup done. Next: Run (preset Auto picks settings for your PC).")
	fmt.Fprintln(out, `Make sure virtualization is on in BIOS and "Windows Hypervisor Platform" is enabled in Windows Features.`)
	return nil
}

func fetchCmdlineTools(root, sdk string, out io.Writer) error {
	zipPath := filepath.Join(root, "cmdline.zip")
	tmp := filepath.Join(root, "tmp")
	defer os.Remove(zipPath)
	defer os.RemoveAll(tmp)

	fmt.Fprintln(out, "Downloading Android command-line tools...")
	if err := download(toolsURL, zipPath); err != nil {
		return err
	}
	fmt.Fprintln(out, "Download complete.")
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	if err := unzip(zipPath, tmp); err != nil {
		return err
	}
	src := filepath.Join(tmp, "cmdline-tools")
	if _, err := os.Stat(filepath.Join(src, "bin", "sdkmanager.bat")); err != nil {
		return errors.New("command-line tools archive did not contain sdkmanager.bat")
	}
	if err := os.MkdirAll(filepath.Join(sdk, "cmdline-tools"), 0755); err != nil {
		return err
	}
	dst := filepath.Join(sdk, "cmdline-tools", "latest")
	_ = os.RemoveAll(dst)
	return os.Rename(src, dst)
}

func download(url, dest string) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "LeanDroid/"+Version)
	client := &http.Client{Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout: 20 * time.Second,
	}}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", url, resp.Status)
	}
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, resp.Body)
	return err
}

func unzip(src, dest string) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()
	for _, f := range r.File {
		target, err := safeJoin(dest, f.Name)
		if err != nil {
			return err
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		w, err := os.Create(target)
		if err != nil {
			rc.Close()
			return err
		}
		_, copyErr := io.Copy(w, rc)
		closeErr := w.Close()
		rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func safeJoin(dest, name string) (string, error) {
	target := filepath.Join(dest, filepath.FromSlash(name))
	rel, err := filepath.Rel(dest, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("illegal zip path %q", name)
	}
	return target, nil
}

func runBatch(out io.Writer, in io.Reader, env []string, bat string, args ...string) error {
	exe := cmdExe()
	cmd := exec.Command(exe)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine:       BatchCommandLine(exe, bat, args),
		HideWindow:    true,
		CreationFlags: 0x08000000,
	}
	cmd.Stdin = in
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.Env = env
	return cmd.Run()
}

func cmdExe() string {
	if p := os.Getenv("ComSpec"); p != "" {
		return p
	}
	return `C:\Windows\System32\cmd.exe`
}

func runEmulator(preset string, out io.Writer) error {
	_, sdk, avdHome := installRoots()
	ini := filepath.Join(avdHome, avdName+".avd", "config.ini")
	if _, err := os.Stat(ini); err != nil {
		return errors.New("Run Setup first.")
	}
	emu := filepath.Join(sdk, "emulator", "emulator.exe")
	if _, err := os.Stat(emu); err != nil {
		return errors.New("Run Setup first.")
	}
	var ram, threads int
	if strings.EqualFold(preset, "auto") || strings.TrimSpace(preset) == "" {
		var err error
		ram, threads, err = hostSpecs()
		if err != nil {
			return err
		}
	}
	p, err := ResolvePreset(preset, ram, threads)
	if err != nil {
		return err
	}
	if err := SetIni(ini, map[string]string{
		"hw.ramSize":             fmt.Sprint(p.RAM),
		"hw.cpu.ncore":           fmt.Sprint(p.Cores),
		"hw.lcd.width":           fmt.Sprint(p.W),
		"hw.lcd.height":          fmt.Sprint(p.H),
		"hw.lcd.density":         fmt.Sprint(p.DPI),
		"hw.gpu.enabled":         "yes",
		"hw.gpu.mode":            "host",
		"hw.keyboard":            "yes",
		"hw.audioInput":          "no",
		"hw.camera.back":         "none",
		"hw.camera.front":        "none",
		"showDeviceFrame":        "no",
		"fastboot.forceColdBoot": "no",
		"vm.heapSize":            "512",
	}); err != nil {
		return err
	}
	env := baseEnv()
	if err := startDetached(emu, []string{
		"-avd", avdName,
		"-feature", "WindowsHypervisorPlatform,Vulkan",
		"-gpu", "host",
		"-no-boot-anim",
		"-netfast",
		"-netspeed", "full",
		"-netdelay", "none",
	}, env); err != nil {
		return err
	}
	fmt.Fprintf(out, "Started %s (%s: %d MB RAM, %d cores, %dx%d).\n", avdName, p.Name, p.RAM, p.Cores, p.W, p.H)
	fmt.Fprintln(out, "Waiting for boot to apply game tweaks...")
	adb, err := adbPath()
	if err != nil {
		return err
	}
	if waitBoot(adb, env) {
		for _, s := range []string{"window_animation_scale", "transition_animation_scale", "animator_duration_scale"} {
			cmd := exec.Command(adb, "shell", "settings", "put", "global", s, "0")
			cmd.Env = env
			_ = cmd.Run()
		}
		fmt.Fprintln(out, "Ready. Open Play Store, sign in, install your games.")
	} else {
		fmt.Fprintln(out, "WARNING: Emulator did not finish booting in time (first boot can be slow).")
	}
	return nil
}

func startDetached(exe string, args []string, env []string) error {
	cmd := exec.Command(exe, args...)
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000 | createNewProcessGroup,
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func waitBoot(adb string, env []string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	wait := exec.CommandContext(ctx, adb, "wait-for-device")
	wait.Env = env
	_ = wait.Run()
	for i := 0; i < 150; i++ {
		cmd := exec.Command(adb, "shell", "getprop", "sys.boot_completed")
		cmd.Env = env
		out, _ := cmd.Output()
		if strings.TrimSpace(string(out)) == "1" {
			return true
		}
		time.Sleep(2 * time.Second)
	}
	return false
}

func installWithAdb(path string, out io.Writer) error {
	adb, err := adbPath()
	if err != nil {
		return err
	}
	cmd := exec.Command(adb, "install", "-r", "-g", path)
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.Env = baseEnv()
	return cmd.Run()
}

func stopEmulator() error {
	adb, err := adbPath()
	if err != nil {
		return err
	}
	cmd := exec.Command(adb, "emu", "kill")
	cmd.Env = baseEnv()
	return cmd.Run()
}

func wipeOS() error {
	_ = stopEmulator()
	time.Sleep(3 * time.Second)
	_, _, avdHome := installRoots()
	return wipeFiles(filepath.Join(avdHome, avdName+".avd"))
}

func pullPackage(pkg string) ([]string, error) {
	pkg = strings.TrimSpace(pkg)
	if pkg == "" {
		return nil, errors.New("provide -Package com.example.game (the game must be installed in the emulator)")
	}
	adb, err := adbPath()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(adb, "shell", "pm", "path", pkg)
	cmd.Env = baseEnv()
	raw, _ := cmd.Output()
	var remotes []string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "package:"))
		if strings.Contains(line, "/") {
			remotes = append(remotes, line)
		}
	}
	if len(remotes) == 0 {
		return nil, fmt.Errorf("package %q not found. Is the emulator running and the game installed?", pkg)
	}
	tmp, err := os.MkdirTemp("", "leandroid-inspect-"+sanitize(pkg))
	if err != nil {
		return nil, err
	}
	var local []string
	for _, remote := range remotes {
		dest := filepath.Join(tmp, filepath.Base(remote))
		pull := exec.Command(adb, "pull", remote, dest)
		pull.Env = baseEnv()
		if err := pull.Run(); err != nil {
			os.RemoveAll(tmp)
			return nil, fmt.Errorf("adb pull %s: %w", remote, err)
		}
		local = append(local, dest)
	}
	return local, nil
}

func sanitize(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "pkg"
	}
	return b.String()
}
