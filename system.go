package main

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	runRegSubKey = `Software\Microsoft\Windows\CurrentVersion\Run`
	runRegValue  = "Blink"
	mutexName    = `Local\BlinkReminderSingleInstance`
)

// acquireSingleInstance creates a named Windows mutex so only one instance runs.
// Returns (handle, true) if this process is the primary instance.
func acquireSingleInstance() (uintptr, bool) {
	h, _, err := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(utf16Ptr(mutexName))))
	if h == 0 {
		return 0, true
	}
	if errno, ok := err.(syscall.Errno); ok && errno == ERROR_ALREADY_EXISTS {
		_, _, _ = procCloseHandle.Call(h)
		return 0, false
	}
	return h, true
}

func releaseSingleInstance(h uintptr) {
	if h != 0 {
		_, _, _ = procCloseHandle.Call(h)
	}
}

// getIdleDuration returns how long since the last mouse or keyboard input on Windows.
func getIdleDuration() time.Duration {
	var lii LASTINPUTINFO
	lii.CbSize = uint32(unsafe.Sizeof(lii))
	ok, _, _ := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&lii)))
	if ok == 0 {
		return 0
	}
	nowTick, _, _ := procGetTickCount.Call()
	elapsedMs := uint32(nowTick) - lii.DwTime
	return time.Duration(elapsedMs) * time.Millisecond
}

// getStartupCommand reads HKCU\...\Run\Blink if present.
func getStartupCommand() (string, bool) {
	var hKey uintptr
	rc, _, _ := procRegOpenKeyExW.Call(
		HKEY_CURRENT_USER,
		uintptr(unsafe.Pointer(utf16Ptr(runRegSubKey))),
		0,
		KEY_READ,
		uintptr(unsafe.Pointer(&hKey)),
	)
	if rc != ERROR_SUCCESS {
		return "", false
	}
	defer procRegCloseKey.Call(hKey)

	valPtr := uintptr(unsafe.Pointer(utf16Ptr(runRegValue)))
	var dataType uint32
	var size uint32
	rc, _, _ = procRegQueryValueExW.Call(
		hKey,
		valPtr,
		0,
		uintptr(unsafe.Pointer(&dataType)),
		0,
		uintptr(unsafe.Pointer(&size)),
	)
	if rc != ERROR_SUCCESS || size == 0 {
		return "", false
	}

	buf := make([]uint16, size/2+1)
	rc, _, _ = procRegQueryValueExW.Call(
		hKey,
		valPtr,
		0,
		uintptr(unsafe.Pointer(&dataType)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if rc != ERROR_SUCCESS {
		return "", false
	}
	return syscall.UTF16ToString(buf), true
}

// isStartupEnabled checks whether HKCU\...\Run\Blink exists.
func isStartupEnabled() bool {
	cmd, ok := getStartupCommand()
	return ok && strings.TrimSpace(cmd) != ""
}

// syncStartupPath updates HKCU\...\Run\Blink if startup is enabled and the exe was moved.
func syncStartupPath() {
	cur, ok := getStartupCommand()
	if !ok {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	want := `"` + exe + `"`
	if !strings.EqualFold(strings.TrimSpace(cur), want) {
		_ = setStartupEnabled(true)
	}
}

// setStartupEnabled adds or removes Blink from HKCU\...\Run.
func setStartupEnabled(enabled bool) error {
	var hKey uintptr
	rc, _, _ := procRegOpenKeyExW.Call(
		HKEY_CURRENT_USER,
		uintptr(unsafe.Pointer(utf16Ptr(runRegSubKey))),
		0,
		KEY_SET_VALUE,
		uintptr(unsafe.Pointer(&hKey)),
	)
	if rc != ERROR_SUCCESS {
		return fmt.Errorf("RegOpenKeyExW failed: %d", rc)
	}
	defer procRegCloseKey.Call(hKey)

	valPtr := uintptr(unsafe.Pointer(utf16Ptr(runRegValue)))
	if !enabled {
		rc, _, _ = procRegDeleteValueW.Call(hKey, valPtr)
		if rc != ERROR_SUCCESS && rc != 2 { // ERROR_FILE_NOT_FOUND = 2
			return fmt.Errorf("RegDeleteValueW failed: %d", rc)
		}
		return nil
	}

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	quoted := `"` + exe + `"`
	u16, err := syscall.UTF16FromString(quoted)
	if err != nil {
		return err
	}
	byteLen := uint32(len(u16) * 2)
	rc, _, _ = procRegSetValueExW.Call(
		hKey,
		valPtr,
		0,
		REG_SZ,
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(byteLen),
	)
	if rc != ERROR_SUCCESS {
		return fmt.Errorf("RegSetValueExW failed: %d", rc)
	}
	return nil
}

// openFileInDefaultApp opens config.json in the user's default editor via ShellExecuteW.
func openFileInDefaultApp(path string) {
	_, _, _ = procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(utf16Ptr("open"))),
		uintptr(unsafe.Pointer(utf16Ptr(path))),
		0,
		0,
		1, // SW_SHOWNORMAL
	)
}
