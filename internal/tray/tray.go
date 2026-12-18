//go:build windows

package tray

import (
	"syscall"
	"unsafe"

	"frameflow/internal/config"
	"frameflow/internal/win32"
)

const (
	wmAppTrayCallback = win32.WM_USER + 20

	cmdToggleTiling = 1001
	cmdRetile       = 1002
	cmdMax2         = 1003
	cmdMax3         = 1004
	cmdMax4         = 1005
	cmdOpenSettings = 1006
	cmdOpenPopup    = 1007
	cmdExit         = 1008

	wmLButtonUp = 0x0202
)

type notifyIconDataW struct {
	CbSize           uint32
	_                uint32 // padding on 64-bit before HWND
	HWnd             win32.HWND
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	_                uint32 // padding on 64-bit before HICON
	HIcon            win32.HICON
	SzTip            [128]uint16
}

var (
	shell32              = syscall.NewLazyDLL("shell32.dll")
	procShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")
)

// Tray manages the Windows system tray icon and popup menu.
type Tray struct {
	hwnd        win32.HWND
	store       *config.Store
	onRetile    func()
	onOpenPopup func()
	onOpenUI    func()
	onExit      func()
	added       bool
}

// New creates a Tray controller bound to the message window.
func New(hwnd uintptr, store *config.Store, onRetile, onOpenPopup, onOpenUI, onExit func()) *Tray {
	return &Tray{
		hwnd:        win32.HWND(hwnd),
		store:       store,
		onRetile:    onRetile,
		onOpenPopup: onOpenPopup,
		onOpenUI:    onOpenUI,
		onExit:      onExit,
	}
}

// Show adds the icon to the Windows notification area.
func (t *Tray) Show() {
	if t.added || t.hwnd == 0 {
		return
	}
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = t.hwnd
	nid.UID = 1
	nid.UFlags = win32.NIF_MESSAGE | win32.NIF_ICON | win32.NIF_TIP
	nid.UCallbackMessage = wmAppTrayCallback
	nid.HIcon = win32.LoadDefaultIcon()
	tip, _ := syscall.UTF16FromString("FrameFlow — Tiling Window Manager")
	copy(nid.SzTip[:], tip)

	r, _, _ := procShellNotifyIconW.Call(win32.NIM_ADD, uintptr(unsafe.Pointer(&nid)))
	if r != 0 {
		t.added = true
	}
}

// Remove removes the icon from the notification area.
func (t *Tray) Remove() {
	if !t.added || t.hwnd == 0 {
		return
	}
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = t.hwnd
	nid.UID = 1
	_, _, _ = procShellNotifyIconW.Call(win32.NIM_DELETE, uintptr(unsafe.Pointer(&nid)))
	t.added = false
}

// HandleMessage processes tray icon mouse events and menu commands.
func (t *Tray) HandleMessage(wparam, lparam uintptr) {
	switch lparam {
	case wmLButtonUp, win32.WM_LBUTTONDBLCLK:
		if t.onOpenPopup != nil {
			t.onOpenPopup()
		}
	case win32.WM_RBUTTONUP:
		t.showContextMenu()
	}
}

func (t *Tray) showContextMenu() {
	cfg := t.store.Get()
	menu := win32.CreatePopupMenu()
	if menu == 0 {
		return
	}
	defer win32.DestroyMenu(menu)

	win32.AppendMenu(menu, win32.MF_STRING, cmdOpenPopup, "Quick Settings Popup...")
	win32.AppendMenu(menu, win32.MF_STRING, cmdOpenSettings, "Full Settings Dashboard...")
	win32.AppendMenu(menu, win32.MF_SEPARATOR, 0, "")

	toggleFlags := uint32(win32.MF_STRING)
	if cfg.Enabled {
		toggleFlags |= win32.MF_CHECKED
	}
	win32.AppendMenu(menu, toggleFlags, cmdToggleTiling, "Enable Tiling (Alt+Shift+T)")
	win32.AppendMenu(menu, win32.MF_STRING, cmdRetile, "Retile Windows (Alt+Shift+R)")
	win32.AppendMenu(menu, win32.MF_SEPARATOR, 0, "")

	f2 := uint32(win32.MF_STRING)
	if cfg.MaxWindows == 2 {
		f2 |= win32.MF_CHECKED
	}
	f3 := uint32(win32.MF_STRING)
	if cfg.MaxWindows == 3 {
		f3 |= win32.MF_CHECKED
	}
	f4 := uint32(win32.MF_STRING)
	if cfg.MaxWindows == 4 {
		f4 |= win32.MF_CHECKED
	}
	win32.AppendMenu(menu, f2, cmdMax2, "Max 2 Windows (Alt+Shift+2)")
	win32.AppendMenu(menu, f3, cmdMax3, "Max 3 Windows (Alt+Shift+3)")
	win32.AppendMenu(menu, f4, cmdMax4, "Max 4 Windows (Alt+Shift+4)")
	win32.AppendMenu(menu, win32.MF_SEPARATOR, 0, "")
	win32.AppendMenu(menu, win32.MF_STRING, cmdExit, "Exit FrameFlow")

	pt, _ := win32.GetCursorPos()
	win32.SetForegroundWindow(t.hwnd)
	cmd := win32.TrackPopupMenu(menu, win32.TPM_RIGHTALIGN|win32.TPM_BOTTOMALIGN|win32.TPM_RETURNCMD, pt.X, pt.Y, t.hwnd)
	t.executeCommand(cmd)
}

func (t *Tray) executeCommand(cmd uint32) {
	if cmd == 0 {
		return
	}
	cfg := t.store.Get()
	switch cmd {
	case cmdToggleTiling:
		cfg.Enabled = !cfg.Enabled
		_ = t.store.Update(cfg, true)
		if t.onRetile != nil {
			t.onRetile()
		}
	case cmdRetile:
		if t.onRetile != nil {
			t.onRetile()
		}
	case cmdMax2:
		cfg.MaxWindows = 2
		_ = t.store.Update(cfg, true)
		if t.onRetile != nil {
			t.onRetile()
		}
	case cmdMax3:
		cfg.MaxWindows = 3
		_ = t.store.Update(cfg, true)
		if t.onRetile != nil {
			t.onRetile()
		}
	case cmdMax4:
		cfg.MaxWindows = 4
		_ = t.store.Update(cfg, true)
		if t.onRetile != nil {
			t.onRetile()
		}
	case cmdOpenPopup:
		if t.onOpenPopup != nil {
			t.onOpenPopup()
		}
	case cmdOpenSettings:
		if t.onOpenUI != nil {
			t.onOpenUI()
		}
	case cmdExit:
		if t.onExit != nil {
			t.onExit()
		}
	}
}
