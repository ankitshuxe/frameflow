//go:build windows

package autostart

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

const (
	hkeyCurrentUser = uintptr(0x80000001)
	keyRead         = 0x20019
	keyWrite        = 0x20006
	regSZ           = 1
	runKeyPath      = `Software\Microsoft\Windows\CurrentVersion\Run`
	appValueName    = "FrameFlow"
)

var (
	advapi32             = syscall.NewLazyDLL("advapi32.dll")
	procRegOpenKeyExW    = advapi32.NewProc("RegOpenKeyExW")
	procRegCloseKey      = advapi32.NewProc("RegCloseKey")
	procRegSetValueExW   = advapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW  = advapi32.NewProc("RegDeleteValueW")
	procRegQueryValueExW = advapi32.NewProc("RegQueryValueExW")
)

// IsEnabled checks whether SnapLayout is registered to launch on Windows boot.
func IsEnabled() bool {
	subkey, _ := syscall.UTF16PtrFromString(runKeyPath)
	var hkey uintptr
	r, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subkey)), 0, keyRead, uintptr(unsafe.Pointer(&hkey)))
	if r != 0 {
		return false
	}
	defer procRegCloseKey.Call(hkey)

	valName, _ := syscall.UTF16PtrFromString(appValueName)
	r2, _, _ := procRegQueryValueExW.Call(hkey, uintptr(unsafe.Pointer(valName)), 0, 0, 0, 0)
	return r2 == 0
}

// SetEnabled adds or removes the SnapLayout Run registry entry for the current user.
func SetEnabled(enable bool) error {
	subkey, _ := syscall.UTF16PtrFromString(runKeyPath)
	var hkey uintptr
	r, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subkey)), 0, keyWrite, uintptr(unsafe.Pointer(&hkey)))
	if r != 0 {
		return fmt.Errorf("RegOpenKeyExW failed with code %d", r)
	}
	defer procRegCloseKey.Call(hkey)

	valName, _ := syscall.UTF16PtrFromString(appValueName)
	if !enable {
		r2, _, _ := procRegDeleteValueW.Call(hkey, uintptr(unsafe.Pointer(valName)))
		// 2 == ERROR_FILE_NOT_FOUND (already removed)
		if r2 != 0 && r2 != 2 {
			return fmt.Errorf("RegDeleteValueW failed with code %d", r2)
		}
		return nil
	}

	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := `"` + exePath + `"`
	utf16Val, _ := syscall.UTF16FromString(cmd)
	byteLen := uint32(len(utf16Val) * 2)

	r2, _, _ := procRegSetValueExW.Call(
		hkey,
		uintptr(unsafe.Pointer(valName)),
		0,
		regSZ,
		uintptr(unsafe.Pointer(&utf16Val[0])),
		uintptr(byteLen),
	)
	if r2 != 0 {
		return fmt.Errorf("RegSetValueExW failed with code %d", r2)
	}
	return nil
}
