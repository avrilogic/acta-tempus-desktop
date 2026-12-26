package winapi

import (
	"fmt"
	"image"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var (
	dllGdi32 = syscall.NewLazyDLL("gdi32.dll")

	procPrivateExtractIcons = dllUser32.NewProc("PrivateExtractIconsW")
	procGetIconInfo         = dllUser32.NewProc("GetIconInfo")
	procDestroyIcon         = dllUser32.NewProc("DestroyIcon")
	procGetDC               = dllUser32.NewProc("GetDC")
	procReleaseDC           = dllUser32.NewProc("ReleaseDC")
	procGetDIBits           = dllGdi32.NewProc("GetDIBits")
	procDeleteObject        = dllGdi32.NewProc("DeleteObject")
)

type iconInfo struct {
	isIcon   int32
	hotspotX uint32
	hotspotY uint32
	mask     uintptr
	color    uintptr
}

type bitmapInfo struct {
	size          uint32
	width, height int32
	planes, bits  uint16
	compression   uint32
	imageSize     uint32
	xPerM, yPerM  int32
	used, needed  uint32
	colors        [256]uint32 // room for a palette that GetDIBits may write
}

// Icon returns the first icon of an exe, size pixels wide and high.
func Icon(exePath string, size int) (*image.NRGBA, error) {
	name, err := syscall.UTF16PtrFromString(exePath)
	if err != nil {
		return nil, err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var icon uintptr
	n, _, _ := procPrivateExtractIcons.Call(uintptr(unsafe.Pointer(name)), 0, uintptr(size), uintptr(size),
		uintptr(unsafe.Pointer(&icon)), 0, 1, 0)
	if icon == 0 || n == 0 || n == 0xFFFFFFFF {
		return nil, fmt.Errorf("%s hat kein Symbol", exePath)
	}
	defer procDestroyIcon.Call(icon)
	var info iconInfo
	if ok, _, err := procGetIconInfo.Call(icon, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return nil, fmt.Errorf("GetIconInfo: %w", err)
	}
	defer procDeleteObject.Call(info.mask)
	if info.color == 0 {
		return nil, fmt.Errorf("%s hat nur ein einfarbiges Symbol", exePath)
	}
	defer procDeleteObject.Call(info.color)

	pix, err := bitmapBits(info.color, size)
	if err != nil {
		return nil, err
	}
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	var alpha byte
	for i := 0; i < len(pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = pix[i+2], pix[i+1], pix[i], pix[i+3]
		alpha |= pix[i+3]
	}
	if alpha != 0 {
		return img, nil
	}
	// An icon without transparency of its own: the mask is white outside.
	mask, err := bitmapBits(info.mask, size)
	if err != nil {
		return nil, err
	}
	for i := 0; i < len(mask); i += 4 {
		if mask[i] == 0 {
			img.Pix[i+3] = 0xff
		}
	}
	return img, nil
}

// bitmapBits reads a bitmap as BGRA, the top line first.
func bitmapBits(bitmap uintptr, size int) ([]byte, error) {
	dc, _, _ := procGetDC.Call(0)
	if dc == 0 {
		return nil, fmt.Errorf("GetDC schlug fehl")
	}
	defer procReleaseDC.Call(0, dc)
	info := bitmapInfo{size: 40, width: int32(size), height: -int32(size), planes: 1, bits: 32}
	pix := make([]byte, size*size*4)
	lines, _, err := procGetDIBits.Call(dc, bitmap, 0, uintptr(size),
		uintptr(unsafe.Pointer(&pix[0])), uintptr(unsafe.Pointer(&info)), 0)
	if int(lines) != size {
		return nil, fmt.Errorf("GetDIBits: %w", err)
	}
	return pix, nil
}

// RunningExes returns the paths of the running programs by lower-case file
// name. Programs of other accounts, which cannot be read, are left out.
func RunningExes() (map[string]string, error) {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(snap)
	out := map[string]string{}
	var p syscall.ProcessEntry32
	p.Size = uint32(unsafe.Sizeof(p))
	for err = syscall.Process32First(snap, &p); err == nil; err = syscall.Process32Next(snap, &p) {
		name := strings.ToLower(syscall.UTF16ToString(p.ExeFile[:]))
		if _, known := out[name]; known {
			continue
		}
		if path := exePath(p.ProcessID); path != "" {
			out[name] = path
		}
	}
	return out, nil
}
