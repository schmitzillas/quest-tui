//go:build windows

package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"
)

func windowString(hwnd uintptr, key propertyKey) string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED) == nil {
		defer windows.CoUninitialize()
	}
	var store unsafe.Pointer
	hr, _, _ := procSHGetPropertyStoreForWindow.Call(hwnd, uintptr(unsafe.Pointer(&iidIPropertyStore)), uintptr(unsafe.Pointer(&store)))
	if failed(hr) || store == nil {
		return fmt.Sprintf("store %x", hr)
	}
	defer comRelease(store)
	var pv struct {
		vt  uint16
		_   [3]uint16
		val *uint16
		_   uintptr
	}
	hr = comCall(store, 5, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&pv)))
	if failed(hr) || pv.vt != vtLPWSTR {
		return fmt.Sprintf("value %x type %d", hr, pv.vt)
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(pv.val))
	return windows.UTF16PtrToString(pv.val)
}
func TestMissionHostArguments(t *testing.T) {
	exe := `C:\Mission App\quest.exe`
	args := []string{"--db", `C:\User Data\Test.db`, "tui"}
	if !strings.Contains(relaunchCommand(exe, args), `"C:\Mission App\quest.exe" --db "C:\User Data\Test.db" tui`) {
		t.Fatal(relaunchCommand(exe, args))
	}
}

// Explicit opt-in because this test briefly creates a real console.
func TestMissionConsoleIcon(t *testing.T) {
	if os.Getenv("MISSION_TEST_WINDOW") != "1" {
		t.Skip("requires interactive Windows desktop")
	}
	if path := os.Getenv("MISSION_TEST_RESULT"); path != "" {
		result := "no visible conhost"
		if hwnd := classicConsoleWindow(); hwnd != 0 {
			const wmGetIcon = 0x7f
			initial, _, _ := procIsWindowVisible.Call(hwnd)
			before, _, _ := procSendMessageW.Call(hwnd, wmGetIcon, 1, 0)
			release, err := prepareAppWindow(nil)
			if err != nil {
				os.WriteFile(path, []byte(err.Error()), 0600)
				return
			}
			defer release()
			time.Sleep(1800 * time.Millisecond)
			small, _, _ := procSendMessageW.Call(hwnd, wmGetIcon, 0, 0)
			large, _, _ := procSendMessageW.Call(hwnd, wmGetIcon, 1, 0)
			id := windowString(hwnd, pkeyAppUserModelID)
			resource := windowString(hwnd, pkeyRelaunchIcon)
			exe, _ := executablePath()
			result = fmt.Sprintf("small=%x large=%x before=%x app=%q icon=%q", small, large, before, id, resource)
			visible, _, _ := procIsWindowVisible.Call(hwnd)
			result += fmt.Sprintf(" initially=%d visible=%d", initial, visible)
			if initial == 0 && visible != 0 && id == appID && resource == iconLocation(findIcon(), exe) && large != before && small != 0 && large != 0 && os.Getenv("MISSION_IN_PLACE") == "1" {
				result = "ok"
			}
		}
		if e := os.WriteFile(path, []byte(result), 0600); e != nil {
			t.Fatal(e)
		}
		return
	}
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "icon-result.txt")
	t.Setenv("MISSION_TEST_RESULT", path)
	if e := launchMission(exe, []string{"-test.run=TestMissionConsoleIcon"}); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 100; i++ {
		if b, e := os.ReadFile(path); e == nil && len(b) > 0 {
			if string(b) != "ok" {
				t.Fatal(string(b))
			}
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("no response")
}
