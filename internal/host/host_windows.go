//go:build windows

package host

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	kernel32                      = syscall.NewLazyDLL("kernel32.dll")
	procGlobalMemoryStatusEx      = kernel32.NewProc("GlobalMemoryStatusEx")
	procIsProcessorFeaturePresent = kernel32.NewProc("IsProcessorFeaturePresent")
)

const pfVirtFirmwareEnabled = 21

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

func totalRAMMB() int {
	var m memoryStatusEx
	m.Length = uint32(unsafe.Sizeof(m))
	r, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m)))
	if r == 0 {
		return 0
	}
	return int(m.TotalPhys / (1 << 20))
}

func virtualizationEnabled() Tri {
	r, _, _ := procIsProcessorFeaturePresent.Call(pfVirtFirmwareEnabled)
	if r != 0 {
		return Yes
	}
	// When a hypervisor is already running, Windows can report "no" here even
	// though virtualization is on, so only treat it as a likely "no".
	return No
}

// WinHvPlatform.dll ships with the "Windows Hypervisor Platform" feature and
// is what the emulator loads for acceleration.
func hypervisorPlatform() Tri {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	if _, err := os.Stat(filepath.Join(root, "System32", "WinHvPlatform.dll")); err == nil {
		return Yes
	}
	return No
}

// Display adapters are listed under the "Display adapters" device class.
func gpus() []string {
	const class = `SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}`
	var out []string
	seen := map[string]bool{}
	for i := 0; i < 32; i++ {
		name := readRegString(fmt.Sprintf(`%s\%04d`, class, i), "DriverDesc")
		if name == "" || seen[name] || strings.Contains(name, "Remote Display") {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

func readRegString(path, value string) string {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}
	var key syscall.Handle
	if err := syscall.RegOpenKeyEx(syscall.HKEY_LOCAL_MACHINE, p, 0, syscall.KEY_READ, &key); err != nil {
		return ""
	}
	defer syscall.RegCloseKey(key)
	v, err := syscall.UTF16PtrFromString(value)
	if err != nil {
		return ""
	}
	var typ, n uint32
	if err := syscall.RegQueryValueEx(key, v, nil, &typ, nil, &n); err != nil || typ != syscall.REG_SZ || n == 0 {
		return ""
	}
	buf := make([]uint16, n/2+1)
	if err := syscall.RegQueryValueEx(key, v, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &n); err != nil {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func hideOwnConsole() {
	var pids [2]uint32
	r, _, _ := kernel32.NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&pids[0])), 2)
	if r == 1 {
		kernel32.NewProc("FreeConsole").Call()
	}
}
