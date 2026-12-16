//go:build windows

package app

import (
	"bytes"
	"errors"
	"os/exec"
	"path"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

const (
	wsOverlapped   = 0x00000000
	wsCaption      = 0x00C00000
	wsSysMenu      = 0x00080000
	wsThickFrame   = 0x00040000
	wsMinimizeBox  = 0x00020000
	wsMaximizeBox  = 0x00010000
	wsVisible      = 0x10000000
	wsChild        = 0x40000000
	wsTabStop      = 0x00010000
	wsVScroll      = 0x00200000
	wsHScroll      = 0x00100000
	wsBorder       = 0x00800000
	esMultiline    = 0x0004
	esAutoVScroll  = 0x0040
	esAutoHScroll  = 0x0080
	esReadOnly     = 0x0800
	esWantReturn   = 0x1000
	lbsNotify      = 0x0001
	cbsDropDownList = 0x0003

	wmDestroy     = 0x0002
	wmSize        = 0x0005
	wmCommand     = 0x0111
	wmTimer       = 0x0113
	wmAppLog      = 0x8000 + 1
	wmAppFiles    = 0x8000 + 2
	wmSetText     = 0x000C
	emSetSel      = 0x00B1
	emReplaceSel  = 0x00C2
	emScrollCaret = 0x00B7
	lbReset       = 0x0184
	lbAddString   = 0x0180
	lbGetCurSel   = 0x0188
	lbGetText     = 0x0189
	lbGetTextLen  = 0x018A
	cbAddString   = 0x0143
	cbSetCurSel   = 0x014E
	cbGetCurSel   = 0x0147

	swShow = 5
	mbYesNo = 0x00000004
	mbIconWarn = 0x00000030
	idYes = 6

	idDoctor = 100
	idSetup = 101
	idRun = 102
	idStop = 103
	idWipe = 104
	idInstall = 105
	idPlay = 106
	idPlayClear = 107
	idPlaySettings = 108
	idRefresh = 109
	idUp = 110
	idPull = 111
	idPush = 112
	idLog = 200
	idPath = 201
	idList = 202
	idPreset = 203
	idHost   = 300
	idBack   = 120
	idHome   = 121
	idRecent = 122
	idVolUp  = 123
	idVolDn  = 124
	idRotate = 125
	idFiles  = 126
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")

	procRegisterClassExW = user32.NewProc("RegisterClassExW")
	procCreateWindowExW  = user32.NewProc("CreateWindowExW")
	procDefWindowProcW   = user32.NewProc("DefWindowProcW")
	procGetMessageW      = user32.NewProc("GetMessageW")
	procTranslateMessage = user32.NewProc("TranslateMessage")
	procDispatchMessageW = user32.NewProc("DispatchMessageW")
	procPostQuitMessage  = user32.NewProc("PostQuitMessage")
	procShowWindow       = user32.NewProc("ShowWindow")
	procUpdateWindow     = user32.NewProc("UpdateWindow")
	procSendMessageW     = user32.NewProc("SendMessageW")
	procPostMessageW     = user32.NewProc("PostMessageW")
	procMessageBoxW      = user32.NewProc("MessageBoxW")
	procGetClientRect    = user32.NewProc("GetClientRect")
	procMoveWindow       = user32.NewProc("MoveWindow")
	procSetWindowTextW   = user32.NewProc("SetWindowTextW")
	procGetWindowTextW   = user32.NewProc("GetWindowTextW")
	procGetOpenFileNameW  = comdlg32.NewProc("GetOpenFileNameW")
	procGetSaveFileNameW  = comdlg32.NewProc("GetSaveFileNameW")
	procEnumWindows       = user32.NewProc("EnumWindows")
	procIsWindowVisible   = user32.NewProc("IsWindowVisible")
	procGetWindowRect     = user32.NewProc("GetWindowRect")
	procSetParent         = user32.NewProc("SetParent")
	procGetWindowLongPtrW = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW = user32.NewProc("SetWindowLongPtrW")
	procSetTimer          = user32.NewProc("SetTimer")
)

type wndClassEx struct {
	Size, Style                        uint32
	WndProc                            uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	IconSm                             uintptr
}

type msg struct {
	HWND, Message, WParam, LParam uintptr
	Time                          uint32
	PtX, PtY                      int32
}

type rect struct{ Left, Top, Right, Bottom int32 }

type openFileName struct {
	StructSize      uint32
	Owner           uintptr
	Instance        uintptr
	Filter          *uint16
	CustomFilter    *uint16
	MaxCustomFilter uint32
	FilterIndex     uint32
	File            *uint16
	MaxFile         uint32
	FileTitle       *uint16
	MaxFileTitle    uint32
	InitialDir      *uint16
	Title           *uint16
	Flags           uint32
	FileOffset      uint16
	FileExtension   uint16
	DefExt          *uint16
	CustData        uintptr
	Hook            uintptr
	TemplateName    *uint16
	PvReserved      uintptr
	DwReserved      uint32
	FlagsEx         uint32
}

var (
	guiHWND   uintptr
	logHWND   uintptr
	listHWND  uintptr
	pathHWND  uintptr
	presetHWND uintptr
	hostHWND   uintptr
	emuHWND    uintptr
	filesOpen  bool
	rotated    bool
	enumCB     uintptr
	remoteDir  = "/sdcard"
	presets    = []string{"auto", "lean", "balanced", "gaming"}
)

func launchGUI() int {
	class, _ := syscall.UTF16PtrFromString("LeanDroidWindow")
	title, _ := syscall.UTF16PtrFromString("LeanDroid")
	wc := wndClassEx{
		Size:       uint32(unsafe.Sizeof(wndClassEx{})),
		WndProc:    syscall.NewCallback(wndProc),
		Instance:   mustInstance(),
		Background: 15 + 1, // COLOR_BTNFACE + 1
		ClassName:  class,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(class)),
		uintptr(unsafe.Pointer(title)),
		wsOverlapped|wsCaption|wsSysMenu|wsThickFrame|wsMinimizeBox|wsMaximizeBox|wsVisible,
		80, 60, 980, 680,
		0, 0, wc.Instance, 0,
	)
	if hwnd == 0 {
		return 1
	}
	guiHWND = hwnd
	procShowWindow.Call(hwnd, swShow)
	procUpdateWindow.Call(hwnd)
	appendLog("LeanDroid " + Version + "\r\nGoogle's Android emulator, with Play Store actions and a file browser.\r\nRun Doctor, then Setup, then Run.\r\n")
	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	return 0
}

func mustInstance() uintptr {
	k := syscall.NewLazyDLL("kernel32.dll")
	p := k.NewProc("GetModuleHandleW")
	h, _, _ := p.Call(0)
	return h
}

func wndProc(hwnd, message, wParam, lParam uintptr) uintptr {
	switch message {
	case 0x0001: // WM_CREATE
		buildControls(hwnd)
		return 0
	case wmSize:
		layout(hwnd)
		return 0
	case wmCommand:
		handleCommand(hwnd, wParam)
		return 0
	case wmAppLog:
		appendLog(popMsg(&logQ))
		return 0
	case wmAppFiles:
		fillFiles(popMsg(&fileQ))
		return 0
	case wmTimer:
		dockEmulator()
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return r
}

func buildControls(parent uintptr) {
	mk := func(class, text string, id int, style uintptr) uintptr {
		c, _ := syscall.UTF16PtrFromString(class)
		t, _ := syscall.UTF16PtrFromString(text)
		h, _, _ := procCreateWindowExW.Call(0,
			uintptr(unsafe.Pointer(c)), uintptr(unsafe.Pointer(t)),
			wsChild|wsVisible|style, 0, 0, 10, 10,
			parent, uintptr(id), mustInstance(), 0)
		return h
	}
	btn := func(text string, id int) { mk("BUTTON", text, id, wsTabStop) }
	btn("Back", idBack)
	btn("Home", idHome)
	btn("Recent", idRecent)
	btn("Vol +", idVolUp)
	btn("Vol -", idVolDn)
	btn("Rotate", idRotate)
	btn("APK", idInstall)
	btn("Play", idPlay)
	btn("Files", idFiles)
	btn("Run", idRun)
	btn("Stop", idStop)
	presetHWND = mk("COMBOBOX", "", idPreset, wsTabStop|uintptr(cbsDropDownList)|wsVScroll)
	for _, p := range presets {
		ps, _ := syscall.UTF16PtrFromString(p)
		procSendMessageW.Call(presetHWND, cbAddString, 0, uintptr(unsafe.Pointer(ps)))
	}
	procSendMessageW.Call(presetHWND, cbSetCurSel, 0, 0)
	btn("Setup", idSetup)
	btn("Check", idDoctor)
	btn("Wipe", idWipe)
	hostHWND = mk("STATIC", "", idHost, 0)
	pathHWND = mk("EDIT", remoteDir, idPath, wsBorder|esAutoHScroll|wsTabStop)
	btn("Up", idUp)
	btn("Refresh", idRefresh)
	btn("Pull", idPull)
	btn("Push", idPush)
	listHWND = mk("LISTBOX", "", idList, wsBorder|wsVScroll|uintptr(lbsNotify)|wsTabStop)
	logHWND = mk("EDIT", "", idLog, wsBorder|esReadOnly|esAutoHScroll)
	procShowWindow.Call(pathHWND, 0)
	procShowWindow.Call(listHWND, 0)
	procShowWindow.Call(findChild(parent, idUp), 0)
	procShowWindow.Call(findChild(parent, idRefresh), 0)
	procShowWindow.Call(findChild(parent, idPull), 0)
	procShowWindow.Call(findChild(parent, idPush), 0)
	layout(parent)
	procSetTimer.Call(parent, 1, 400, 0)
}

func layout(hwnd uintptr) {
	var r rect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	w := int(r.Right)
	h := int(r.Bottom)
	if w < 240 || h < 200 {
		return
	}
	move := func(id int, x, y, ww, hh int) {
		ch := findChild(hwnd, id)
		if ch != 0 {
			procMoveWindow.Call(ch, uintptr(x), uintptr(y), uintptr(ww), uintptr(hh), 1)
		}
	}
	rail := 76
	status := 22
	drawer := 0
	if filesOpen {
		drawer = 280
	}
	side := []int{idBack, idHome, idRecent, idVolUp, idVolDn, idRotate, idInstall, idPlay, idFiles, idRun}
	for i, id := range side {
		move(id, 4, 6+i*32, rail-8, 28)
	}
	procMoveWindow.Call(presetHWND, 4, uintptr(6+len(side)*32), uintptr(rail-8), 200, 1)
	move(idSetup, 4, h-status-32*3-8, rail-8, 28)
	move(idDoctor, 4, h-status-32*2-8, rail-8, 28)
	move(idStop, 4, h-status-32-8, rail-8, 28)
	move(idWipe, 4, h-status-36, rail-8, 28)
	stageX := rail
	stageW := w - rail - drawer
	procMoveWindow.Call(hostHWND, uintptr(stageX), 0, uintptr(stageW), uintptr(h-status), 1)
	if emuHWND != 0 {
		procMoveWindow.Call(emuHWND, 0, 0, uintptr(stageW), uintptr(h-status), 1)
	}
	show := uintptr(0)
	if filesOpen {
		show = swShow
	}
	dx := stageX + stageW
	for _, id := range []int{idPath, idUp, idRefresh, idPull, idPush, idList} {
		procShowWindow.Call(findChild(hwnd, id), show)
	}
	if filesOpen {
		move(idPath, dx+6, 8, drawer-12, 24)
		move(idUp, dx+6, 36, 64, 24)
		move(idRefresh, dx+74, 36, 64, 24)
		move(idPull, dx+142, 36, 64, 24)
		move(idPush, dx+210, 36, 64, 24)
		procMoveWindow.Call(listHWND, uintptr(dx+6), 66, uintptr(drawer-12), uintptr(h-status-74), 1)
	}
	procMoveWindow.Call(logHWND, 0, uintptr(h-status), uintptr(w), uintptr(status), 1)
}

func findChild(parent uintptr, id int) uintptr {
	p := user32.NewProc("GetDlgItem")
	h, _, _ := p.Call(parent, uintptr(id))
	return h
}

func handleCommand(hwnd, wParam uintptr) {
	id := int(wParam & 0xffff)
	note := wParam >> 16
	if id == idList && note == 2 {
		name := selectedFile()
		if strings.HasSuffix(name, "/") {
			next := path.Join(pathText(), strings.TrimSuffix(name, "/"))
			setPath(next)
			go refreshDir(next)
		}
		return
	}
	onCommand(hwnd, id)
}

var (
	logQ  []string
	fileQ []string
	qMu   sync.Mutex
)

func pushMsg(q *[]string, msgID uintptr, s string) {
	qMu.Lock()
	*q = append(*q, s)
	qMu.Unlock()
	procPostMessageW.Call(guiHWND, msgID, 0, 0)
}

func popMsg(q *[]string) string {
	qMu.Lock()
	defer qMu.Unlock()
	if len(*q) == 0 {
		return ""
	}
	s := (*q)[0]
	*q = (*q)[1:]
	return s
}

func postLog(s string) { pushMsg(&logQ, wmAppLog, s) }

func onCommand(hwnd uintptr, id int) {
	switch id {
	case idDoctor:
		go job("Doctor", func(log func(string)) error { return doctor(&guiWriter{log}) })
	case idSetup:
		go job("Setup", func(log func(string)) error { return setup(&guiWriter{log}) })
	case idRun:
		p := selectedPreset()
		go job("Run "+p, func(log func(string)) error { return runEmulator(p, &guiWriter{log}) })
	case idStop:
		go job("Stop", func(log func(string)) error { return stopEmulator() })
	case idWipe:
		if !confirm(hwnd, "Wipe the virtual device? All games and data inside it are deleted.") {
			return
		}
		go job("Wipe", func(log func(string)) error { return wipeOS() })
	case idInstall:
		f := pickOpen(hwnd, "Android package\x00*.apk\x00\x00", "Install APK")
		if f == "" {
			return
		}
		go job("Install", func(log func(string)) error { return installAPK(f, &guiWriter{log}) })
	case idPlay:
		go keyJob("Play Store", "am", "start", "-a", "android.intent.action.MAIN", "-n", "com.android.vending/com.google.android.finsky.activities.MainActivity")
	case idBack:
		go keyJob("Back", "input", "keyevent", "4")
	case idHome:
		go keyJob("Home", "input", "keyevent", "3")
	case idRecent:
		go keyJob("Recents", "input", "keyevent", "187")
	case idVolUp:
		go keyJob("Volume", "input", "keyevent", "24")
	case idVolDn:
		go keyJob("Volume", "input", "keyevent", "25")
	case idRotate:
		go func() {
			rotated = !rotated
			v := "0"
			if rotated {
				v = "1"
			}
			_ = adbShell("settings", "put", "system", "accelerometer_rotation", "0")
			_ = adbShell("settings", "put", "system", "user_rotation", v)
		}()
	case idFiles:
		filesOpen = !filesOpen
		if filesOpen {
			go refreshDir(pathText())
		}
		layout(hwnd)
	case idPlayClear:
		if !confirm(hwnd, "Clear Play Store app data? You will need to sign in again.") {
			return
		}
		go job("Clear Play", func(func(string)) error { return adbShell("pm", "clear", "com.android.vending") })
	case idPlaySettings:
		go job("Play settings", func(func(string)) error {
			return adbShell("am", "start", "-a", "android.settings.APPLICATION_DETAILS_SETTINGS", "-d", "package:com.android.vending")
		})
	case idRefresh:
		dir := pathText()
		go refreshDir(dir)
	case idUp:
		dir := path.Clean(pathText())
		if dir == "/" || dir == "." {
			return
		}
		parent := path.Dir(dir)
		setPath(parent)
		go refreshDir(parent)
	case idPull:
		name := selectedFile()
		if name == "" || strings.HasSuffix(name, "/") {
			postLog("Select a file, not a folder.\r\n")
			return
		}
		remote := path.Join(pathText(), strings.TrimSuffix(name, "/"))
		dest := pickSave(hwnd, path.Base(remote))
		if dest == "" {
			return
		}
		go job("Pull", func(func(string)) error { return adbPull(remote, dest) })
	case idPush:
		local := pickOpen(hwnd, "All files\x00*.*\x00\x00", "Push to emulator")
		if local == "" {
			return
		}
		dir := pathText()
		go job("Push", func(func(string)) error {
			return adbPush(local, path.Join(dir, path.Base(strings.ReplaceAll(local, "\\", "/"))))
		})
	}
}

func job(name string, fn func(log func(string)) error) {
	postLog("\r\n> " + name + "\r\n")
	err := fn(func(s string) { postLog(s) })
	if err != nil {
		postLog("Error: " + err.Error() + "\r\n")
		return
	}
	postLog(name + " finished.\r\n")
}

type guiWriter struct{ log func(string) }

func (g *guiWriter) Write(p []byte) (int, error) {
	s := strings.ReplaceAll(string(p), "\n", "\r\n")
	g.log(s)
	return len(p), nil
}

func appendLog(s string) {
	if logHWND == 0 {
		return
	}
	text, _ := syscall.UTF16PtrFromString(s)
	procSendMessageW.Call(logHWND, emSetSel, ^uintptr(0), ^uintptr(0))
	procSendMessageW.Call(logHWND, emReplaceSel, 0, uintptr(unsafe.Pointer(text)))
	procSendMessageW.Call(logHWND, emScrollCaret, 0, 0)
}

func keyJob(name string, args ...string) {
	job(name, func(func(string)) error { return adbShell(args...) })
}

func dockEmulator() {
	if hostHWND == 0 {
		return
	}
	if enumCB == 0 {
		enumCB = syscall.NewCallback(enumEmulatorWindow)
	}
	bestEmu = 0
	bestArea = 0
	procEnumWindows.Call(enumCB, 0)
	if bestEmu == 0 {
		return
	}
	emuHWND = bestEmu
	procSetParent.Call(emuHWND, hostHWND)
	style, _, _ := procGetWindowLongPtrW.Call(emuHWND, ^uintptr(15))
	const caption = 0x00C00000
	const thick = 0x00040000
	const popup = 0x80000000
	const child = 0x40000000
	style &^= caption | thick | popup
	style |= child
	procSetWindowLongPtrW.Call(emuHWND, ^uintptr(15), style)
	var cr rect
	procGetClientRect.Call(hostHWND, uintptr(unsafe.Pointer(&cr)))
	procMoveWindow.Call(emuHWND, 0, 0, uintptr(cr.Right), uintptr(cr.Bottom), 1)
}

var (
	bestEmu  uintptr
	bestArea int32
)

func enumEmulatorWindow(hwnd, _ uintptr) uintptr {
	vis, _, _ := procIsWindowVisible.Call(hwnd)
	if vis == 0 || hwnd == guiHWND {
		return 1
	}
	buf := make([]uint16, 256)
	procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	title := syscall.UTF16ToString(buf)
	if !strings.Contains(title, "Android Emulator") && !strings.Contains(title, avdName) {
		return 1
	}
	var r rect
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	area := (r.Right - r.Left) * (r.Bottom - r.Top)
	if area > bestArea {
		bestArea = area
		bestEmu = hwnd
	}
	return 1
}

func confirm(hwnd uintptr, text string) bool {
	t, _ := syscall.UTF16PtrFromString(text)
	c, _ := syscall.UTF16PtrFromString("LeanDroid")
	r, _, _ := procMessageBoxW.Call(hwnd, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), mbYesNo|mbIconWarn)
	return r == idYes
}

func selectedPreset() string {
	i, _, _ := procSendMessageW.Call(presetHWND, cbGetCurSel, 0, 0)
	if int(i) < 0 || int(i) >= len(presets) {
		return "auto"
	}
	return presets[i]
}

func pathText() string {
	buf := make([]uint16, 512)
	procGetWindowTextW.Call(pathHWND, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	s := strings.TrimSpace(syscall.UTF16ToString(buf))
	if s == "" {
		return "/sdcard"
	}
	return s
}

func setPath(s string) {
	t, _ := syscall.UTF16PtrFromString(s)
	procSetWindowTextW.Call(pathHWND, uintptr(unsafe.Pointer(t)))
}

func selectedFile() string {
	i, _, _ := procSendMessageW.Call(listHWND, lbGetCurSel, 0, 0)
	if int32(i) < 0 {
		return ""
	}
	n, _, _ := procSendMessageW.Call(listHWND, lbGetTextLen, i, 0)
	buf := make([]uint16, n+1)
	procSendMessageW.Call(listHWND, lbGetText, i, uintptr(unsafe.Pointer(&buf[0])))
	return syscall.UTF16ToString(buf)
}

func fillFiles(raw string) {
	procSendMessageW.Call(listHWND, lbReset, 0, 0)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		t, _ := syscall.UTF16PtrFromString(line)
		procSendMessageW.Call(listHWND, lbAddString, 0, uintptr(unsafe.Pointer(t)))
	}
}

func refreshDir(dir string) {
	out, err := adbOutput("shell", "ls", "-1p", dir)
	if err != nil {
		postLog("File list: " + err.Error() + "\r\n")
		return
	}
	pushMsg(&fileQ, wmAppFiles, out)
}

func adbOutput(args ...string) (string, error) {
	adb, err := adbPath()
	if err != nil {
		return "", err
	}
	cmd := exec.Command(adb, args...)
	cmd.Env = baseEnv()
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(buf.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", errors.New(msg)
	}
	return buf.String(), nil
}

func adbShell(args ...string) error {
	full := append([]string{"shell"}, args...)
	out, err := adbOutput(full...)
	if strings.TrimSpace(out) != "" {
		postLog(out)
		if !strings.HasSuffix(out, "\n") {
			postLog("\r\n")
		}
	}
	return err
}

func adbPull(remote, local string) error {
	_, err := adbOutput("pull", remote, local)
	return err
}

func adbPush(local, remote string) error {
	_, err := adbOutput("push", local, remote)
	return err
}

func pickOpen(owner uintptr, filter, title string) string {
	return pickFile(owner, filter, title, false, "")
}

func pickSave(owner uintptr, name string) string {
	return pickFile(owner, "All files\x00*.*\x00\x00", "Save pulled file", true, name)
}

func pickFile(owner uintptr, filter, title string, save bool, suggested string) string {
	buf := make([]uint16, 32768)
	if suggested != "" {
		u, _ := syscall.UTF16FromString(suggested)
		copy(buf, u)
	}
	filt, _ := syscall.UTF16PtrFromString(filter)
	ttl, _ := syscall.UTF16PtrFromString(title)
	ofn := openFileName{
		Owner:  owner,
		Filter: filt,
		File:   &buf[0],
		MaxFile: uint32(len(buf)),
		Title:  ttl,
		Flags:  0x00080000 | 0x00001000, // OFN_EXPLORER | OFN_FILEMUSTEXIST-ish; explorer always
	}
	ofn.StructSize = uint32(unsafe.Sizeof(ofn))
	var r uintptr
	if save {
		ofn.Flags = 0x00080000 | 0x00000002 // OFN_EXPLORER | OFN_OVERWRITEPROMPT
		r, _, _ = procGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	} else {
		ofn.Flags = 0x00080000 | 0x00001000
		r, _, _ = procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	}
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}
