// Package winapi holds the Windows calls: one instance, the window in front and
// the idle time.
package winapi

import (
	"path/filepath"
	"syscall"
	"unsafe"
)

const errAlreadyExists = syscall.Errno(183)

var (
	dllUser32   = syscall.NewLazyDLL("user32.dll")
	dllKernel32 = syscall.NewLazyDLL("kernel32.dll")

	procGetForegroundWindow       = dllUser32.NewProc("GetForegroundWindow")
	procGetWindowTextW            = dllUser32.NewProc("GetWindowTextW")
	procGetWindowThreadProcessId  = dllUser32.NewProc("GetWindowThreadProcessId")
	procOpenProcess               = dllKernel32.NewProc("OpenProcess")
	procQueryFullProcessImageName = dllKernel32.NewProc("QueryFullProcessImageNameW")
	procCloseHandle               = dllKernel32.NewProc("CloseHandle")
	procCreateMutexW              = dllKernel32.NewProc("CreateMutexW")

	// F-05: idle detection
	procGetLastInputInfo = dllUser32.NewProc("GetLastInputInfo")
	procGetTickCount     = dllKernel32.NewProc("GetTickCount")
)

// singleInstanceMutex holds the OS mutex handle for the lifetime of the process.
var singleInstanceMutex uintptr

// AcquireSingleInstance returns false if another instance is already running.
// Wails has its own lock; this one is what the installer looks for, and what
// versions before 2.0 hold.
func AcquireSingleInstance() bool {
	name, _ := syscall.UTF16PtrFromString("Local\\ScreenDVR_SingleInstance_v1")
	h, _, err := procCreateMutexW.Call(0, 1, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return true // CreateMutex failed; allow startup
	}
	if err == errAlreadyExists {
		procCloseHandle.Call(h)
		return false
	}
	singleInstanceMutex = h // keep handle open until process exits
	return true
}

// ActiveWindow returns the title of the window in front and the path of its
// program.
func ActiveWindow() (title, path string) {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return
	}

	titleBuf := make([]uint16, 512)
	procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&titleBuf[0])), uintptr(len(titleBuf)))
	title = syscall.UTF16ToString(titleBuf)

	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return title, exePath(pid)
}

// ActiveWindowInfo returns the title of the window in front and the file name
// of its program.
func ActiveWindowInfo() (title, exeName string) {
	title, path := ActiveWindow()
	return title, ExeName(path)
}

// ExeName is the file name of a path, "" for none.
func ExeName(path string) string {
	if path == "" {
		return ""
	}
	return filepath.Base(path)
}

// exePath returns the path of a process, or "" when it may not be read.
func exePath(pid uint32) string {
	if pid == 0 {
		return ""
	}
	const processQueryLimitedInformation = 0x1000
	hProc, _, _ := procOpenProcess.Call(processQueryLimitedInformation, 0, uintptr(pid))
	if hProc == 0 {
		return ""
	}
	defer procCloseHandle.Call(hProc)

	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	ret, _, _ := procQueryFullProcessImageName.Call(hProc, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if ret == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

// F-05: IdleMs returns milliseconds since the last user input event.
type lastInputInfo struct {
	cbSize uint32
	dwTime uint32
}

func IdleMs() uint32 {
	var info lastInputInfo
	info.cbSize = uint32(unsafe.Sizeof(info))
	procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&info)))
	tick, _, _ := procGetTickCount.Call()
	return uint32(tick) - info.dwTime
}

var procMessageBoxW = dllUser32.NewProc("MessageBoxW")

// ShowError shows a message box; a program without a console has no other way
// to say why it does not start.
func ShowError(title, text string) {
	const iconError = 0x10
	t, err1 := syscall.UTF16PtrFromString(title)
	m, err2 := syscall.UTF16PtrFromString(text)
	if err1 != nil || err2 != nil {
		return
	}
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), iconError)
}
