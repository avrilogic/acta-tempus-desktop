package main

import (
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	dllUser32   = syscall.NewLazyDLL("user32.dll")
	dllKernel32 = syscall.NewLazyDLL("kernel32.dll")

	procGetForegroundWindow       = dllUser32.NewProc("GetForegroundWindow")
	procGetWindowTextW            = dllUser32.NewProc("GetWindowTextW")
	procGetWindowThreadProcessId  = dllUser32.NewProc("GetWindowThreadProcessId")
	procOpenProcess               = dllKernel32.NewProc("OpenProcess")
	procQueryFullProcessImageName = dllKernel32.NewProc("QueryFullProcessImageNameW")
	procCloseHandle               = dllKernel32.NewProc("CloseHandle")
)

// getActiveWindowInfo gibt Fenstertitel und EXE-Name des aktuell fokussierten
// Fensters zurueck. Gibt leere Strings zurueck wenn kein Fenster aktiv ist.
func getActiveWindowInfo() (title, exeName string) {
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
