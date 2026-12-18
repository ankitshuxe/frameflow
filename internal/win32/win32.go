//go:build windows

package win32

import (
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")

	procEnumWindows              = user32.NewProc("EnumWindows")
	procIsWindow                 = user32.NewProc("IsWindow")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procIsIconic                 = user32.NewProc("IsIconic")
	procIsZoomed                 = user32.NewProc("IsZoomed")
	procGetWindowLongPtrW        = user32.NewProc("GetWindowLongPtrW")
	procGetWindowRect            = user32.NewProc("GetWindowRect")
	procSetWindowPos             = user32.NewProc("SetWindowPos")
	procShowWindow               = user32.NewProc("ShowWindow")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procGetWindowTextW           = user32.NewProc("GetWindowTextW")
	procGetWindowTextLengthW     = user32.NewProc("GetWindowTextLengthW")
	procGetClassNameW            = user32.NewProc("GetClassNameW")
	procGetWindow                = user32.NewProc("GetWindow")
	procMonitorFromWindow        = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW          = user32.NewProc("GetMonitorInfoW")
	procSetWinEventHook          = user32.NewProc("SetWinEventHook")
	procUnhookWinEvent           = user32.NewProc("UnhookWinEvent")
	procRegisterHotKey           = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey         = user32.NewProc("UnregisterHotKey")
	procGetMessageW              = user32.NewProc("GetMessageW")
	procTranslateMessage         = user32.NewProc("TranslateMessage")
	procDispatchMessageW         = user32.NewProc("DispatchMessageW")
	procPostThreadMessageW       = user32.NewProc("PostThreadMessageW")
	procPostMessageW             = user32.NewProc("PostMessageW")
	procPostQuitMessage          = user32.NewProc("PostQuitMessage")
	procRegisterClassExW         = user32.NewProc("RegisterClassExW")
	procCreateWindowExW          = user32.NewProc("CreateWindowExW")
	procDestroyWindow            = user32.NewProc("DestroyWindow")
	procDefWindowProcW           = user32.NewProc("DefWindowProcW")
	procLoadIconW                = user32.NewProc("LoadIconW")
	procLoadCursorW              = user32.NewProc("LoadCursorW")
	procCreatePopupMenu          = user32.NewProc("CreatePopupMenu")
	procAppendMenuW              = user32.NewProc("AppendMenuW")
	procTrackPopupMenu           = user32.NewProc("TrackPopupMenu")
	procDestroyMenu              = user32.NewProc("DestroyMenu")
	procGetCursorPos             = user32.NewProc("GetCursorPos")
	procGetDC                    = user32.NewProc("GetDC")
	procReleaseDC                = user32.NewProc("ReleaseDC")
	procUpdateLayeredWindow      = user32.NewProc("UpdateLayeredWindow")
	procSetProcessDPIAware       = user32.NewProc("SetProcessDPIAware")
	procSetProcessDpiAwarenessC  = user32.NewProc("SetProcessDpiAwarenessContext")

	procOpenProcess               = kernel32.NewProc("OpenProcess")
	procCloseHandle               = kernel32.NewProc("CloseHandle")
	procQueryFullProcessImageNameW = kernel32.NewProc("QueryFullProcessImageNameW")
	procGetModuleHandleW          = kernel32.NewProc("GetModuleHandleW")
	procGetCurrentThreadId        = kernel32.NewProc("GetCurrentThreadId")

	procDwmGetWindowAttribute = dwmapi.NewProc("DwmGetWindowAttribute")
	procDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")

	procShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")

	procCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC           = gdi32.NewProc("DeleteDC")
	procCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	procSelectObject       = gdi32.NewProc("SelectObject")
	procDeleteObject       = gdi32.NewProc("DeleteObject")

	procRegOpenKeyExW    = advapi32.NewProc("RegOpenKeyExW")
	procRegCloseKey      = advapi32.NewProc("RegCloseKey")
	procRegSetValueExW   = advapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW  = advapi32.NewProc("RegDeleteValueW")
	procRegQueryValueExW = advapi32.NewProc("RegQueryValueExW")
)

type (
	HWND      uintptr
	HMONITOR  uintptr
	HANDLE    uintptr
	HINSTANCE uintptr
	HICON     uintptr
	HCURSOR   uintptr
	HMENU     uintptr
	HDC       uintptr
	HBITMAP   uintptr
	HKEY      uintptr
	HWINEVENTHOOK uintptr
)

type RECT struct {
	Left, Top, Right, Bottom int32
}

func (r RECT) Width() int32  { return r.Right - r.Left }
func (r RECT) Height() int32 { return r.Bottom - r.Top }

type POINT struct {
	X, Y int32
}

type SIZE struct {
	CX, CY int32
}

type MONITORINFO struct {
	CbSize    uint32
	RcMonitor RECT
	RcWork    RECT
	DwFlags   uint32
}

type MSG struct {
	Hwnd    HWND
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      POINT
}

type WNDCLASSEXW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     HINSTANCE
	HIcon         HICON
	HCursor       HCURSOR
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       HICON
}

// Window styles & extended styles
const (
	GWL_STYLE   = -16
	GWL_EXSTYLE = -20

	WS_VISIBLE       = 0x10000000
	WS_MINIMIZE      = 0x20000000
	WS_MAXIMIZE      = 0x01000000
	WS_CAPTION       = 0x00C00000
	WS_THICKFRAME    = 0x00040000
	WS_POPUP         = 0x80000000
	WS_CHILD         = 0x40000000
	WS_EX_TOOLWINDOW = 0x00000080
	WS_EX_APPWINDOW  = 0x00040000
	WS_EX_NOACTIVATE = 0x08000000
	WS_EX_LAYERED    = 0x00080000
	WS_EX_TRANSPARENT = 0x00000020
	WS_EX_TOPMOST    = 0x00000008

	GW_OWNER = 4

	SW_RESTORE         = 9
	SW_SHOWNOACTIVATE  = 4
	SW_HIDE            = 0

	SWP_NOZORDER     = 0x0004
	SWP_NOACTIVATE   = 0x0010
	SWP_SHOWWINDOW   = 0x0040
	SWP_ASYNCWINDOWPOS = 0x4000

	HWND_TOPMOST   = ^uintptr(0)     // -1
	HWND_NOTOPMOST = ^uintptr(1)     // -2
	HWND_TOP       = uintptr(0)

	MONITOR_DEFAULTTONEAREST = 0x00000002

	PROCESS_QUERY_LIMITED_INFORMATION = 0x1000

	// DWM attributes
	DWMWA_EXTENDED_FRAME_BOUNDS    = 9
	DWMWA_CLOAKED                  = 14
	DWMWA_WINDOW_CORNER_PREFERENCE = 33
	DWMWA_BORDER_COLOR             = 34

	DWMWCP_DEFAULT    = 0
	DWMWCP_DONOTROUND = 1
	DWMWCP_ROUND      = 2
	DWMWCP_ROUNDSMALL = 3

	DWMWA_COLOR_DEFAULT = 0xFFFFFFFF
	DWMWA_COLOR_NONE    = 0xFFFFFFFE

	// WinEvent constants
	EVENT_SYSTEM_FOREGROUND   = 0x0003
	EVENT_SYSTEM_MOVESIZEEND  = 0x000B
	EVENT_SYSTEM_MINIMIZESTART = 0x0016
	EVENT_SYSTEM_MINIMIZEEND   = 0x0017
	EVENT_OBJECT_CREATE       = 0x8000
	EVENT_OBJECT_DESTROY      = 0x8001
	EVENT_OBJECT_SHOW         = 0x8002
	EVENT_OBJECT_HIDE         = 0x8003
	EVENT_OBJECT_LOCATIONCHANGE = 0x800B
	WINEVENT_OUTOFCONTEXT     = 0x0000
	WINEVENT_SKIPOWNPROCESS   = 0x0002

	// Messages
	WM_DESTROY     = 0x0002
	WM_CLOSE       = 0x0010
	WM_COMMAND     = 0x0111
	WM_HOTKEY      = 0x0312
	WM_USER        = 0x0400
	WM_RBUTTONUP   = 0x0205
	WM_LBUTTONDBLCLK = 0x0203

	// Hotkey modifiers
	MOD_ALT      = 0x0001
	MOD_CONTROL  = 0x0002
	MOD_SHIFT    = 0x0004
	MOD_NOREPEAT = 0x4000

	// Virtual keys
	VK_SPACE = 0x20
	VK_LEFT  = 0x25
	VK_UP    = 0x26
	VK_RIGHT = 0x27
	VK_DOWN  = 0x28

	// Tray
	NIM_ADD        = 0x00000000
	NIM_MODIFY     = 0x00000001
	NIM_DELETE     = 0x00000002
	NIF_MESSAGE    = 0x00000001
	NIF_ICON       = 0x00000002
	NIF_TIP        = 0x00000004
	IDI_APPLICATION = 32512
	IDC_ARROW       = 32512

	MF_STRING    = 0x00000000
	MF_SEPARATOR = 0x00000800
	MF_CHECKED   = 0x00000008
	TPM_RIGHTALIGN  = 0x0008
	TPM_BOTTOMALIGN = 0x0020
	TPM_RETURNCMD   = 0x0100

	ULW_ALPHA = 0x00000002
	AC_SRC_OVER  = 0x00
	AC_SRC_ALPHA = 0x01

	// Registry
	HKEY_CURRENT_USER = HKEY(0x80000001)
	KEY_READ          = 0x20019
	KEY_WRITE         = 0x20006
	REG_SZ            = 1
)

// EnableDPIAwareness sets Per-Monitor V2 DPI awareness on Windows 10/11+,
// falling back safely to SetProcessDPIAware on Windows 8 / 8.1.
func EnableDPIAwareness() {
	if procSetProcessDpiAwarenessC.Find() == nil {
		// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = (DPI_AWARENESS_CONTEXT)-4
		const perMonitorV2 = ^uintptr(3)
		r, _, _ := procSetProcessDpiAwarenessC.Call(perMonitorV2)
		if r != 0 {
			return
		}
	}
	if procSetProcessDPIAware.Find() == nil {
		_, _, _ = procSetProcessDPIAware.Call()
	}
}

func GetModuleHandle() HINSTANCE {
	r, _, _ := procGetModuleHandleW.Call(0)
	return HINSTANCE(r)
}

func GetCurrentThreadId() uint32 {
	r, _, _ := procGetCurrentThreadId.Call()
	return uint32(r)
}

func IsWindow(hwnd HWND) bool {
	r, _, _ := procIsWindow.Call(uintptr(hwnd))
	return r != 0
}

func IsWindowVisible(hwnd HWND) bool {
	r, _, _ := procIsWindowVisible.Call(uintptr(hwnd))
	return r != 0
}

func IsIconic(hwnd HWND) bool {
	r, _, _ := procIsIconic.Call(uintptr(hwnd))
	return r != 0
}

func IsZoomed(hwnd HWND) bool {
	r, _, _ := procIsZoomed.Call(uintptr(hwnd))
	return r != 0
}

func GetWindowLongPtr(hwnd HWND, index int32) uintptr {
	r, _, _ := procGetWindowLongPtrW.Call(uintptr(hwnd), uintptr(index))
	return r
}

func GetOwner(hwnd HWND) HWND {
	r, _, _ := procGetWindow.Call(uintptr(hwnd), GW_OWNER)
	return HWND(r)
}

func GetWindowRect(hwnd HWND) (RECT, bool) {
	var rc RECT
	r, _, _ := procGetWindowRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
	return rc, r != 0
}

func GetExtendedFrameBounds(hwnd HWND) (RECT, bool) {
	var rc RECT
	hr, _, _ := procDwmGetWindowAttribute.Call(
		uintptr(hwnd),
		DWMWA_EXTENDED_FRAME_BOUNDS,
		uintptr(unsafe.Pointer(&rc)),
		unsafe.Sizeof(rc),
	)
	return rc, hr == 0
}

func IsWindowCloaked(hwnd HWND) bool {
	var cloaked uint32
	hr, _, _ := procDwmGetWindowAttribute.Call(
		uintptr(hwnd),
		DWMWA_CLOAKED,
		uintptr(unsafe.Pointer(&cloaked)),
		unsafe.Sizeof(cloaked),
	)
	return hr == 0 && cloaked != 0
}

func SetWindowCornerPreference(hwnd HWND, pref uint32) {
	_, _, _ = procDwmSetWindowAttribute.Call(
		uintptr(hwnd),
		DWMWA_WINDOW_CORNER_PREFERENCE,
		uintptr(unsafe.Pointer(&pref)),
		unsafe.Sizeof(pref),
	)
}

func SetWindowBorderColor(hwnd HWND, colorref uint32) {
	_, _, _ = procDwmSetWindowAttribute.Call(
		uintptr(hwnd),
		DWMWA_BORDER_COLOR,
		uintptr(unsafe.Pointer(&colorref)),
		unsafe.Sizeof(colorref),
	)
}

func SetWindowPos(hwnd HWND, insertAfter uintptr, x, y, cx, cy int32, flags uint32) bool {
	r, _, _ := procSetWindowPos.Call(
		uintptr(hwnd),
		insertAfter,
		uintptr(x),
		uintptr(y),
		uintptr(cx),
		uintptr(cy),
		uintptr(flags),
	)
	return r != 0
}

func ShowWindow(hwnd HWND, cmd int32) bool {
	r, _, _ := procShowWindow.Call(uintptr(hwnd), uintptr(cmd))
	return r != 0
}

func GetForegroundWindow() HWND {
	r, _, _ := procGetForegroundWindow.Call()
	return HWND(r)
}

func SetForegroundWindow(hwnd HWND) bool {
	r, _, _ := procSetForegroundWindow.Call(uintptr(hwnd))
	return r != 0
}

func GetWindowThreadProcessId(hwnd HWND) (threadId uint32, processId uint32) {
	r, _, _ := procGetWindowThreadProcessId.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&processId)))
	return uint32(r), processId
}

func GetWindowText(hwnd HWND) string {
	length, _, _ := procGetWindowTextLengthW.Call(uintptr(hwnd))
	if length == 0 {
		return ""
	}
	buf := make([]uint16, length+1)
	_, _, _ = procGetWindowTextW.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&buf[0])), length+1)
	return syscall.UTF16ToString(buf)
}

func GetClassName(hwnd HWND) string {
	buf := make([]uint16, 256)
	n, _, _ := procGetClassNameW.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func GetProcessName(pid uint32) string {
	if pid == 0 {
		return ""
	}
	h, _, _ := procOpenProcess.Call(PROCESS_QUERY_LIMITED_INFORMATION, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer procCloseHandle.Call(h)

	buf := make([]uint16, 512)
	size := uint32(len(buf))
	r, _, _ := procQueryFullProcessImageNameW.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r == 0 {
		return ""
	}
	fullPath := syscall.UTF16ToString(buf[:size])
	return filepath.Base(fullPath)
}

func MonitorFromWindow(hwnd HWND) HMONITOR {
	r, _, _ := procMonitorFromWindow.Call(uintptr(hwnd), MONITOR_DEFAULTTONEAREST)
	return HMONITOR(r)
}

func GetMonitorInfo(hmon HMONITOR) (MONITORINFO, bool) {
	var mi MONITORINFO
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	r, _, _ := procGetMonitorInfoW.Call(uintptr(hmon), uintptr(unsafe.Pointer(&mi)))
	return mi, r != 0
}

func EnumWindows(fn func(HWND) bool) {
	cb := syscall.NewCallback(func(hwnd uintptr, lparam uintptr) uintptr {
		if fn(HWND(hwnd)) {
			return 1
		}
		return 0
	})
	_, _, _ = procEnumWindows.Call(cb, 0)
}

func SetWinEventHook(eventMin, eventMax uint32, cb uintptr) HWINEVENTHOOK {
	r, _, _ := procSetWinEventHook.Call(
		uintptr(eventMin),
		uintptr(eventMax),
		0,
		cb,
		0,
		0,
		WINEVENT_OUTOFCONTEXT|WINEVENT_SKIPOWNPROCESS,
	)
	return HWINEVENTHOOK(r)
}

func UnhookWinEvent(hook HWINEVENTHOOK) {
	if hook != 0 {
		_, _, _ = procUnhookWinEvent.Call(uintptr(hook))
	}
}

func RegisterHotKey(hwnd HWND, id int32, modifiers, vk uint32) bool {
	r, _, _ := procRegisterHotKey.Call(uintptr(hwnd), uintptr(id), uintptr(modifiers), uintptr(vk))
	return r != 0
}

func UnregisterHotKey(hwnd HWND, id int32) {
	_, _, _ = procUnregisterHotKey.Call(uintptr(hwnd), uintptr(id))
}

func GetMessage(msg *MSG) int32 {
	r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(msg)), 0, 0, 0)
	return int32(r)
}

func TranslateMessage(msg *MSG) {
	_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(msg)))
}

func DispatchMessage(msg *MSG) {
	_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(msg)))
}

func PostThreadMessage(tid uint32, msg uint32, wparam, lparam uintptr) {
	_, _, _ = procPostThreadMessageW.Call(uintptr(tid), uintptr(msg), wparam, lparam)
}

func PostMessage(hwnd HWND, msg uint32, wparam, lparam uintptr) {
	_, _, _ = procPostMessageW.Call(uintptr(hwnd), uintptr(msg), wparam, lparam)
}

func PostQuitMessage(code int32) {
	_, _, _ = procPostQuitMessage.Call(uintptr(code))
}

func RegisterClassEx(wc *WNDCLASSEXW) uint16 {
	r, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(wc)))
	return uint16(r)
}

func CreateWindowEx(exStyle uint32, className, windowName string, style uint32, x, y, w, h int32, parent HWND, menu HMENU, inst HINSTANCE) HWND {
	cn, _ := syscall.UTF16PtrFromString(className)
	var wn *uint16
	if windowName != "" {
		wn, _ = syscall.UTF16PtrFromString(windowName)
	}
	r, _, _ := procCreateWindowExW.Call(
		uintptr(exStyle),
		uintptr(unsafe.Pointer(cn)),
		uintptr(unsafe.Pointer(wn)),
		uintptr(style),
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		uintptr(parent),
		uintptr(menu),
		uintptr(inst),
		0,
	)
	return HWND(r)
}

func DestroyWindow(hwnd HWND) {
	_, _, _ = procDestroyWindow.Call(uintptr(hwnd))
}

func DefWindowProc(hwnd HWND, msg uint32, wparam, lparam uintptr) uintptr {
	r, _, _ := procDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wparam, lparam)
	return r
}

func LoadDefaultIcon() HICON {
	r, _, _ := procLoadIconW.Call(0, uintptr(IDI_APPLICATION))
	return HICON(r)
}

func LoadDefaultCursor() HCURSOR {
	r, _, _ := procLoadCursorW.Call(0, uintptr(IDC_ARROW))
	return HCURSOR(r)
}

func CreatePopupMenu() HMENU {
	r, _, _ := procCreatePopupMenu.Call()
	return HMENU(r)
}

func AppendMenu(menu HMENU, flags uint32, id uintptr, text string) {
	var ptr uintptr
	if text != "" {
		u, _ := syscall.UTF16PtrFromString(text)
		ptr = uintptr(unsafe.Pointer(u))
	}
	_, _, _ = procAppendMenuW.Call(uintptr(menu), uintptr(flags), id, ptr)
}

func TrackPopupMenu(menu HMENU, flags uint32, x, y int32, hwnd HWND) uint32 {
	r, _, _ := procTrackPopupMenu.Call(uintptr(menu), uintptr(flags), uintptr(x), uintptr(y), 0, uintptr(hwnd), 0)
	return uint32(r)
}

func DestroyMenu(menu HMENU) {
	_, _, _ = procDestroyMenu.Call(uintptr(menu))
}

func GetCursorPos() (POINT, bool) {
	var pt POINT
	r, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	return pt, r != 0
}

// ParseHexColorToCOLORREF converts "#RRGGBB" to Win32 COLORREF (0x00BBGGRR).
func ParseHexColorToCOLORREF(hex string) uint32 {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(hex) != 6 {
		return 0x00F8BD38 // fallback sky blue
	}
	var r, g, b uint32
	for i := 0; i < 6; i++ {
		c := hex[i]
		var v uint32
		switch {
		case c >= '0' && c <= '9':
			v = uint32(c - '0')
		case c >= 'a' && c <= 'f':
			v = uint32(c-'a') + 10
		case c >= 'A' && c <= 'F':
			v = uint32(c-'A') + 10
		}
		switch i {
		case 0:
			r |= v << 4
		case 1:
			r |= v
		case 2:
			g |= v << 4
		case 3:
			g |= v
		case 4:
			b |= v << 4
		case 5:
			b |= v
		}
	}
	return (b << 16) | (g << 8) | r
}

// ParseHexColorARGB converts "#RRGGBB" to GDI+ ARGB (0xFFRRGGBB).
func ParseHexColorARGB(hex string) uint32 {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(hex) != 6 {
		return 0xFF38BDF8
	}
	var rgb uint32
	for i := 0; i < 6; i++ {
		c := hex[i]
		var v uint32
		switch {
		case c >= '0' && c <= '9':
			v = uint32(c - '0')
		case c >= 'a' && c <= 'f':
			v = uint32(c-'a') + 10
		case c >= 'A' && c <= 'F':
			v = uint32(c-'A') + 10
		}
		rgb = (rgb << 4) | v
	}
	return 0xFF000000 | rgb
}
