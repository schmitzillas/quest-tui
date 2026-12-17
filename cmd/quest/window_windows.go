//go:build windows

package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// appID groups the Mission console window, the Start menu shortcut and a pinned
// taskbar entry into one taskbar button that is separate from other terminals.
const (
	appID       = "Schmitzillas.Mission"
	appName     = "Mission"
	mutexName   = `Local\Schmitzillas.Mission.Window`
	iconFile    = "mission.ico"
	shortcutLnk = "Mission.lnk"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	ole32    = windows.NewLazySystemDLL("ole32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procGetConsoleWindow            = kernel32.NewProc("GetConsoleWindow")
	procSetConsoleTitleW            = kernel32.NewProc("SetConsoleTitleW")
	procFindWindowW                 = user32.NewProc("FindWindowW")
	procGetClassNameW               = user32.NewProc("GetClassNameW")
	procSetForegroundWindow         = user32.NewProc("SetForegroundWindow")
	procShowWindow                  = user32.NewProc("ShowWindow")
	procIsWindowVisible             = user32.NewProc("IsWindowVisible")
	procIsIconic                    = user32.NewProc("IsIconic")
	procSendMessageW                = user32.NewProc("SendMessageW")
	procLoadImageW                  = user32.NewProc("LoadImageW")
	procGetSystemMetrics            = user32.NewProc("GetSystemMetrics")
	procExtractIconExW              = shell32.NewProc("ExtractIconExW")
	procSHGetPropertyStoreForWindow = shell32.NewProc("SHGetPropertyStoreForWindow")
	procCoCreateInstance            = ole32.NewProc("CoCreateInstance")
)

var (
	clsidShellLink    = windows.GUID{Data1: 0x00021401, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIShellLinkW    = windows.GUID{Data1: 0x000214F9, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIPersistFile   = windows.GUID{Data1: 0x0000010B, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIPropertyStore = windows.GUID{Data1: 0x886D8EEB, Data2: 0x8CF2, Data3: 0x4446, Data4: [8]byte{0x8D, 0x02, 0xCD, 0xBA, 0x1D, 0xBD, 0xCF, 0x99}}
	fmtidAppUserModel = windows.GUID{Data1: 0x9F4C2855, Data2: 0x9F79, Data3: 0x4B39, Data4: [8]byte{0xA8, 0xD0, 0xE1, 0xD4, 0x2D, 0xE1, 0xD5, 0xF3}}
)

type propertyKey struct {
	fmtid windows.GUID
	pid   uint32
}

var (
	pkeyRelaunchCommand     = propertyKey{fmtidAppUserModel, 2}
	pkeyRelaunchIcon        = propertyKey{fmtidAppUserModel, 3}
	pkeyRelaunchDisplayName = propertyKey{fmtidAppUserModel, 4}
	pkeyAppUserModelID      = propertyKey{fmtidAppUserModel, 5}
)

// propVariant mirrors PROPVARIANT for VT_EMPTY and VT_LPWSTR values.
type propVariant struct {
	vt  uint16
	_   [3]uint16
	val uintptr
	_   uintptr
}

const (
	vtEmpty  = 0
	vtLPWSTR = 31
)

// prepareAppWindow makes sure only one Mission TUI runs. When another one is
// already open, it brings that window to the front and returns errAlreadyRunning.
// In a classic console window it sets title, icon and taskbar identity.
func prepareAppWindow(args []string) (func(), error) {
	// A pseudoconsole has no visible window that Mission can brand. Launch
	// before taking the instance mutex so the new process can acquire it.
	dedicated := os.Getenv("MISSION_HOSTED") == "1"
	hwnd := classicConsoleWindow()
	if dedicated && hwnd == 0 {
		return func() {}, fmt.Errorf("Mission console window unavailable")
	}
	id, _ := windows.UTF16PtrFromString(appID)
	shell32.NewProc("SetCurrentProcessExplicitAppUserModelID").Call(uintptr(unsafe.Pointer(id)))
	if hwnd == 0 && os.Getenv("MISSION_IN_PLACE") != "1" {
		exe, err := executablePath()
		if err != nil {
			return func() {}, err
		}
		if err := launchMission(exe, args); err != nil {
			return func() {}, fmt.Errorf("open Mission window: %w (set MISSION_IN_PLACE=1 to stay in this terminal)", err)
		}

		return func() {}, errWindowLaunched
	}
	name, _ := windows.UTF16PtrFromString(mutexName)
	mutex, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		if mutex != 0 {
			windows.CloseHandle(mutex)
		}
		focusExistingWindow()
		return func() {}, errAlreadyRunning
	}
	// Window initialization must also run when the mutex is unavailable.
	title, _ := windows.UTF16PtrFromString(appName)
	procSetConsoleTitleW.Call(uintptr(unsafe.Pointer(title)))

	cleanup := func() {
		if mutex != 0 {
			windows.CloseHandle(mutex)
		}
	}
	if hwnd == 0 {
		// Windows Terminal or another host: its window, icon and taskbar
		// button belong to the terminal, not to Mission.
		return cleanup, nil
	}
	// Explorer, pinned shortcuts and the Start menu can also start a
	// standalone console directly without going through launchMission.
	if !dedicated && os.Getenv("MISSION_IN_PLACE") != "1" {
		var pid uint32
		count, _, _ := kernel32.NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&pid)), 1)
		dedicated = count == 1 && pid == uint32(os.Getpid())
	}
	// A visible host may already have registered its default button with Explorer.
	// Re-show dedicated windows only after identity and both icons are ready.
	if dedicated {
		procShowWindow.Call(hwnd, windows.SW_HIDE)
	}
	icon := findIcon()
	setWindowIdentity(hwnd, icon, false)
	restoreIcon := setWindowIcon(hwnd, icon)
	if dedicated {
		procShowWindow.Call(hwnd, windows.SW_SHOW)
		procSetForegroundWindow.Call(hwnd)
	}
	return func() {
		if dedicated {
			procShowWindow.Call(hwnd, windows.SW_HIDE)
		}
		setWindowIdentity(hwnd, "", true)
		restoreIcon()
		cleanup()
	}, nil
}

// Use a clean STARTUPINFO. Redirected standard handles from os/exec
// can cause conhost to exit successfully without starting its client.
func launchMission(exe string, args []string) error {
	app, e := windows.UTF16PtrFromString(conhostPath())
	if e != nil {
		return e
	}
	line, e := windows.UTF16PtrFromString(relaunchCommand(exe, args))
	if e != nil {
		return e
	}
	env := []string{"MISSION_IN_PLACE=1", "MISSION_HOSTED=1"}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if !strings.EqualFold(key, "MISSION_IN_PLACE") && !strings.EqualFold(key, "MISSION_HOSTED") {
			env = append(env, entry)
		}
	}
	sort.Slice(env, func(i, j int) bool { return strings.ToUpper(env[i]) < strings.ToUpper(env[j]) })
	var block []uint16
	for _, s := range env {
		u, e := windows.UTF16FromString(s)
		if e != nil {
			return e
		}
		block = append(block, u...)
	}
	block = append(block, 0)
	var si windows.StartupInfo
	si.Cb = uint32(unsafe.Sizeof(si))
	const startfTitleIsAppID = 0x1000
	si.Title, _ = windows.UTF16PtrFromString(appID)
	si.Flags = windows.STARTF_USESHOWWINDOW | startfTitleIsAppID
	si.ShowWindow = windows.SW_HIDE
	var pi windows.ProcessInformation
	if e := windows.CreateProcess(app, line, nil, nil, false, windows.CREATE_UNICODE_ENVIRONMENT, &block[0], nil, &si, &pi); e != nil {
		return e
	}
	windows.CloseHandle(pi.Thread)
	windows.CloseHandle(pi.Process)
	return nil
}

func focusExistingWindow() {
	title, _ := windows.UTF16PtrFromString(appName)
	hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(title)))
	if hwnd == 0 {
		fmt.Fprintln(os.Stderr, "Mission is already open.")
		return
	}
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		procShowWindow.Call(hwnd, 9) // SW_RESTORE
	}
	procSetForegroundWindow.Call(hwnd)
}

// classicConsoleWindow returns the conhost window, or 0 under a pseudo console
// such as Windows Terminal.
func classicConsoleWindow() uintptr {
	hwnd, _, _ := procGetConsoleWindow.Call()
	if hwnd == 0 {
		return 0
	}
	if visible, _, _ := procIsWindowVisible.Call(hwnd); visible == 0 && os.Getenv("MISSION_HOSTED") != "1" {
		return 0
	}
	buf := make([]uint16, 64)
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if windows.UTF16ToString(buf[:n]) != "ConsoleWindowClass" {
		return 0
	}
	return hwnd
}

func executablePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return filepath.Abs(exe)
}

func iconStoreDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "quest-tui"), nil
}

// findIcon looks for mission.ico next to quest.exe, then in %AppData%\quest-tui.
// It returns "" when there is none; the exe's own icon is used then.
func findIcon() string {
	var dirs []string
	if exe, err := executablePath(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	if dir, err := iconStoreDir(); err == nil {
		dirs = append(dirs, dir)
	}
	for _, dir := range dirs {
		p := filepath.Join(dir, iconFile)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func setWindowIcon(hwnd uintptr, icon string) func() {
	const (
		wmSetIcon      = 0x0080
		iconSmall      = 0
		iconBig        = 1
		imageIcon      = 1
		lrLoadFromFile = 0x0010
		smCxIcon       = 11
		smCxSmIcon     = 49
	)
	var big, small uintptr
	if icon != "" {
		p, _ := windows.UTF16PtrFromString(icon)
		size := func(metric uintptr) uintptr { v, _, _ := procGetSystemMetrics.Call(metric); return v }
		big, _, _ = procLoadImageW.Call(0, uintptr(unsafe.Pointer(p)), imageIcon, size(smCxIcon), size(smCxIcon), lrLoadFromFile)
		small, _, _ = procLoadImageW.Call(0, uintptr(unsafe.Pointer(p)), imageIcon, size(smCxSmIcon), size(smCxSmIcon), lrLoadFromFile)
	}
	if exe, err := executablePath(); err == nil && (big == 0 || small == 0) {
		p, _ := windows.UTF16PtrFromString(exe)
		procExtractIconExW.Call(uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&big)), uintptr(unsafe.Pointer(&small)), 1)
	}
	var oldBig, oldSmall uintptr
	if big != 0 {
		oldBig, _, _ = procSendMessageW.Call(hwnd, wmSetIcon, iconBig, big)
	}
	if small != 0 {
		oldSmall, _, _ = procSendMessageW.Call(hwnd, wmSetIcon, iconSmall, small)
	}
	return func() {
		if big != 0 {
			procSendMessageW.Call(hwnd, wmSetIcon, iconBig, oldBig)
		}
		if small != 0 {
			procSendMessageW.Call(hwnd, wmSetIcon, iconSmall, oldSmall)
		}
	}
}

// relaunchCommand is how the taskbar starts Mission again from a pin:
// in its own conhost window, never inside Windows Terminal.
func relaunchCommand(exe string, args []string) string {
	parts := []string{syscall.EscapeArg(conhostPath()), syscall.EscapeArg(exe)}
	for _, a := range args {
		parts = append(parts, syscall.EscapeArg(a))
	}
	return strings.Join(parts, " ")
}

func conhostPath() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return filepath.Join(root, "System32", "conhost.exe")
}

func iconLocation(icon, exe string) string {
	if icon != "" {
		return icon + ",0"
	}
	return exe + ",0"
}

// setWindowIdentity gives the console window Mission's AppUserModelID so the
// taskbar shows it as its own app; clear removes it again before exit.
func setWindowIdentity(hwnd uintptr, icon string, clear bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err == nil {
		defer windows.CoUninitialize()
	}
	var store unsafe.Pointer
	hr, _, _ := procSHGetPropertyStoreForWindow.Call(hwnd, uintptr(unsafe.Pointer(&iidIPropertyStore)), uintptr(unsafe.Pointer(&store)))
	if failed(hr) || store == nil {
		return
	}
	defer comRelease(store)
	if clear {
		for _, k := range []propertyKey{pkeyAppUserModelID, pkeyRelaunchCommand, pkeyRelaunchDisplayName, pkeyRelaunchIcon} {
			setProperty(store, k, "", true)
		}
		comCall(store, 7) // Commit
		return
	}
	exe, err := executablePath()
	if err != nil {
		return
	}
	setProperty(store, pkeyRelaunchCommand, relaunchCommand(exe, os.Args[1:]), false)
	setProperty(store, pkeyRelaunchDisplayName, appName, false)
	setProperty(store, pkeyRelaunchIcon, iconLocation(icon, exe), false)
	setProperty(store, pkeyAppUserModelID, appID, false)
	comCall(store, 7) // Commit
}

func setProperty(store unsafe.Pointer, key propertyKey, value string, empty bool) uintptr {
	pv := propVariant{vt: vtEmpty}
	var s *uint16
	if !empty {
		s, _ = windows.UTF16PtrFromString(value)
		pv = propVariant{vt: vtLPWSTR, val: uintptr(unsafe.Pointer(s))}
	}
	hr := comCall(store, 6, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&pv))) // SetValue
	runtime.KeepAlive(s)
	return hr
}

// createShortcut writes a Start menu entry that opens Mission in its own window
// with Mission's icon and taskbar identity. It returns the shortcut's path.
func createShortcut(iconSource string, extraArgs []string) (string, error) {
	exe, err := executablePath()
	if err != nil {
		return "", err
	}
	if iconSource != "" {
		if !strings.EqualFold(filepath.Ext(iconSource), ".ico") {
			return "", fmt.Errorf("icon must be an .ico file")
		}
		dir, err := iconStoreDir()
		if err != nil {
			return "", err
		}
		if err := copyFile(iconSource, filepath.Join(dir, iconFile)); err != nil {
			return "", fmt.Errorf("copy icon: %w", err)
		}
	}
	icon := findIcon()
	appData, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	lnk := filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", shortcutLnk)
	if err := os.MkdirAll(filepath.Dir(lnk), 0o755); err != nil {
		return "", err
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err == nil {
		defer windows.CoUninitialize()
	}
	var link unsafe.Pointer
	hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidShellLink)), 0, 1 /* CLSCTX_INPROC_SERVER */, uintptr(unsafe.Pointer(&iidIShellLinkW)), uintptr(unsafe.Pointer(&link)))
	if failed(hr) {
		return "", fmt.Errorf("create shell link: 0x%08x", uint32(hr))
	}
	defer comRelease(link)

	args := []string{syscall.EscapeArg(exe)}
	for _, a := range extraArgs {
		args = append(args, syscall.EscapeArg(a))
	}
	iconPath, iconIndex := exe, 0
	if icon != "" {
		iconPath = icon
	}
	steps := []struct {
		name  string
		index int
		args  []uintptr
	}{
		{"SetPath", 20, []uintptr{wstr(conhostPath())}},
		{"SetArguments", 11, []uintptr{wstr(strings.Join(args, " "))}},
		{"SetWorkingDirectory", 9, []uintptr{wstr(filepath.Dir(exe))}},
		{"SetDescription", 7, []uintptr{wstr("Missions, plan, calendar and focus timer")}},
		{"SetIconLocation", 17, []uintptr{wstr(iconPath), uintptr(iconIndex)}},
	}
	for _, s := range steps {
		if hr := comCall(link, s.index, s.args...); failed(hr) {
			return "", fmt.Errorf("%s: 0x%08x", s.name, uint32(hr))
		}
	}

	var store unsafe.Pointer
	if hr := comCall(link, 0, uintptr(unsafe.Pointer(&iidIPropertyStore)), uintptr(unsafe.Pointer(&store))); failed(hr) {
		return "", fmt.Errorf("query property store: 0x%08x", uint32(hr))
	}
	defer comRelease(store)
	if hr := setProperty(store, pkeyAppUserModelID, appID, false); failed(hr) {
		return "", fmt.Errorf("set AppUserModelID: 0x%08x", uint32(hr))
	}
	if hr := comCall(store, 7); failed(hr) {
		return "", fmt.Errorf("commit properties: 0x%08x", uint32(hr))
	}

	var file unsafe.Pointer
	if hr := comCall(link, 0, uintptr(unsafe.Pointer(&iidIPersistFile)), uintptr(unsafe.Pointer(&file))); failed(hr) {
		return "", fmt.Errorf("query persist file: 0x%08x", uint32(hr))
	}
	defer comRelease(file)
	if hr := comCall(file, 6, wstr(lnk), 1); failed(hr) { // Save(path, fRemember=TRUE)
		return "", fmt.Errorf("save shortcut: 0x%08x", uint32(hr))
	}
	return lnk, nil
}

// wstr returns a NUL-terminated UTF-16 pointer. Go's heap does not move, and
// the COM calls copy the string before returning.
func wstr(s string) uintptr {
	p, _ := windows.UTF16PtrFromString(s)
	return uintptr(unsafe.Pointer(p))
}

func comCall(obj unsafe.Pointer, index int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, uintptr(index)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	return r
}

func comRelease(obj unsafe.Pointer) { comCall(obj, 2) }

func failed(hr uintptr) bool { return int32(uint32(hr)) < 0 }

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
