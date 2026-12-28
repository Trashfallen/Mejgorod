package main

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const appUserModelID = "Trashfallen.Mejgorod"

var (
	modShell32                      = windows.NewLazySystemDLL("shell32.dll")
	procSHGetPropertyStoreForWindow = modShell32.NewProc("SHGetPropertyStoreForWindow")
	modUser32                       = windows.NewLazySystemDLL("user32.dll")
	procShowWindow                  = modUser32.NewProc("ShowWindow")
	procSetForegroundWindow         = modUser32.NewProc("SetForegroundWindow")
	procIsIconic                    = modUser32.NewProc("IsIconic")
	procPostMessageW                = modUser32.NewProc("PostMessageW")
	procAllowSetForegroundWindow    = modUser32.NewProc("AllowSetForegroundWindow")
)

// CSS uses #RRGGBB while Windows COLORREF uses 0x00BBGGRR.
func captionColor(rgb uint32) uint32 {
	return (rgb&0xff)<<16 | rgb&0xff00 | (rgb>>16)&0xff
}

func setCaptionTheme(hwnd windows.HWND, dark bool, bg, text uint32) {
	dwm := windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	set := func(attr uintptr, value uint32) bool {
		hr, _, _ := dwm.Call(uintptr(hwnd), attr, uintptr(unsafe.Pointer(&value)), unsafe.Sizeof(value))
		return hr == 0
	}
	var mode uint32
	if dark {
		mode = 1
	}
	if !set(20, mode) { // DWMWA_USE_IMMERSIVE_DARK_MODE
		set(19, mode) // earlier Windows 10 builds
	}
	set(35, captionColor(bg))   // DWMWA_CAPTION_COLOR
	set(36, captionColor(text)) // DWMWA_TEXT_COLOR
}

// Release the icons after the window's message loop exits.
func setWindowIcons(hwnd windows.HWND) func() {

	metrics := modUser32.NewProc("GetSystemMetrics")
	create := modUser32.NewProc("CreateIconFromResourceEx")
	send := modUser32.NewProc("SendMessageW")
	var icons []uintptr
	for kind, metric := range []uintptr{49, 11} { // ICON_SMALL, ICON_BIG: SM_CXSMICON, SM_CXICON
		size, _, _ := metrics.Call(metric)
		handle, _, _ := create.Call(uintptr(unsafe.Pointer(&faviconPNG[0])), uintptr(len(faviconPNG)), 1, 0x00030000, size, size, 0)
		if handle != 0 {
			send.Call(uintptr(hwnd), 0x0080, uintptr(kind), handle) // WM_SETICON
			icons = append(icons, handle)
		}
	}
	return func() {
		destroy := modUser32.NewProc("DestroyIcon")
		for _, handle := range icons {
			destroy.Call(handle)
		}
	}
}

type propertyKey struct {
	fmtid windows.GUID
	pid   uint32
}

// PROPVARIANT: 8 байт заголовка + 16 байт значения на x64.
type propVariant struct {
	vt  uint16
	_   [3]uint16
	val uintptr
	_   uintptr
}

type iPropertyStoreVtbl struct {
	QueryInterface, AddRef, Release, GetCount, GetAt, GetValue, SetValue, Commit uintptr
}

type iPropertyStore struct{ vtbl *iPropertyStoreVtbl }

var (
	iidPropertyStore = windows.GUID{Data1: 0x886D8EEB, Data2: 0x8CF2, Data3: 0x4446, Data4: [8]byte{0x8D, 0x02, 0xCD, 0xBA, 0x1D, 0xBD, 0xCF, 0x99}}
	fmtAppUserModel  = windows.GUID{Data1: 0x9F4C2855, Data2: 0x9F79, Data3: 0x4B39, Data4: [8]byte{0xA8, 0xD0, 0xE1, 0xD4, 0x2D, 0xE1, 0xD5, 0xF3}}
)

const (
	pkRelaunchCommand = 2
	pkRelaunchIcon    = 3
	pkRelaunchName    = 4
	pkAppID           = 5
	vtLPWSTR          = 31
)

// tagWindow даёт окну свой значок на панели задач и команду для закрепления.
func tagWindow(hwnd windows.HWND, exe string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err == nil {
		defer windows.CoUninitialize()
	}
	var ps *iPropertyStore
	if r, _, _ := procSHGetPropertyStoreForWindow.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&iidPropertyStore)), uintptr(unsafe.Pointer(&ps))); r != 0 || ps == nil {
		return fmt.Errorf("SHGetPropertyStoreForWindow: 0x%x", r)
	}
	defer syscall.SyscallN(ps.vtbl.Release, uintptr(unsafe.Pointer(ps)))
	set := func(pid uint32, value string) error {
		s, _ := windows.UTF16PtrFromString(value)
		pv := propVariant{vt: vtLPWSTR, val: uintptr(unsafe.Pointer(s))}
		key := propertyKey{fmtAppUserModel, pid}
		r, _, _ := syscall.SyscallN(ps.vtbl.SetValue, uintptr(unsafe.Pointer(ps)), uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&pv)))
		runtime.KeepAlive(s)
		if r != 0 {
			return fmt.Errorf("SetValue %d: 0x%x", pid, r)
		}
		return nil
	}
	// команду перезапуска задают до ID: чтобы закрепленный значок запускал основной процесс
	for _, p := range []struct {
		pid uint32
		val string
	}{
		{pkRelaunchCommand, `"` + exe + `"`},
		{pkRelaunchName, appName},
		{pkRelaunchIcon, exe + ",0"},
		{pkAppID, appUserModelID},
	} {
		if err := set(p.pid, p.val); err != nil {
			return err
		}
	}
	syscall.SyscallN(ps.vtbl.Commit, uintptr(unsafe.Pointer(ps)))
	return nil
}

func focusWindow(hwnd windows.HWND) {
	if r, _, _ := procIsIconic.Call(uintptr(hwnd)); r != 0 {
		procShowWindow.Call(uintptr(hwnd), 9) // SW_RESTORE
	}
	procSetForegroundWindow.Call(uintptr(hwnd))
}

func closeWindow(hwnd windows.HWND) {
	procPostMessageW.Call(uintptr(hwnd), 0x0010, 0, 0) // WM_CLOSE
}

// allowForeground - второй запуск программы разрешает первой вывести окно вперёд.
func allowForeground() {
	procAllowSetForegroundWindow.Call(0xFFFFFFFF) // ASFW_ANY
}
