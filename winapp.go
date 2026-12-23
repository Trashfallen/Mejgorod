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
