package winapi

import (
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"screen-dvr/internal/eventlog"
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

	// F-07: global hotkey
	procRegisterHotKey   = dllUser32.NewProc("RegisterHotKey")
	procUnregisterHotKey = dllUser32.NewProc("UnregisterHotKey")
	procGetMessage       = dllUser32.NewProc("GetMessageW")
	procTranslateMessage = dllUser32.NewProc("TranslateMessage")
	procDispatchMessage  = dllUser32.NewProc("DispatchMessageW")
)

// singleInstanceMutex holds the OS mutex handle for the lifetime of the process.
var singleInstanceMutex uintptr

// AcquireSingleInstance returns false if another instance is already running.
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

func ActiveWindowInfo() (title, exeName string) {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return
	}

	titleBuf := make([]uint16, 512)
	procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&titleBuf[0])), uintptr(len(titleBuf)))
	title = syscall.UTF16ToString(titleBuf)

	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return
	}

	const processQueryLimitedInformation = 0x1000
	hProc, _, _ := procOpenProcess.Call(processQueryLimitedInformation, 0, uintptr(pid))
	if hProc == 0 {
		return
	}
	defer procCloseHandle.Call(hProc)

	exeBuf := make([]uint16, 512)
	n := uint32(len(exeBuf))
	ret, _, _ := procQueryFullProcessImageName.Call(hProc, 0, uintptr(unsafe.Pointer(&exeBuf[0])), uintptr(unsafe.Pointer(&n)))
	if ret != 0 {
		exeName = filepath.Base(syscall.UTF16ToString(exeBuf[:n]))
	}
	return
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

// F-07: global hotkey Ctrl+Shift+R
const (
	wmHotkey = 0x0312
	modCtrl  = 0x0002
	modShift = 0x0004
	hotkeyID = 1
	vkR      = 0x52
)

// win32MSG mirrors Win32 MSG (48 bytes on 64-bit Windows).
type win32MSG struct {
	hwnd    uintptr
	message uint32
	_pad    uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	ptX     int32
	ptY     int32
}

// StartHotkeyListener registers Ctrl+Shift+R and sends on ch whenever it fires.
func StartHotkeyListener(ch chan<- struct{}) {
	go func() {
		runtime.LockOSThread()
		ret, _, _ := procRegisterHotKey.Call(0, hotkeyID, modCtrl|modShift, vkR)
		if ret == 0 {
			eventlog.Add("Hotkey Ctrl+Shift+R konnte nicht registriert werden")
			return
		}
		defer procUnregisterHotKey.Call(0, hotkeyID)
		eventlog.Add("Hotkey Ctrl+Shift+R registriert")

		var m win32MSG
		for {
			ret, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if ret == 0 || ret == ^uintptr(0) {
				break
			}
			if m.message == wmHotkey && m.wParam == hotkeyID {
				select {
				case ch <- struct{}{}:
				default:
				}
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
}
