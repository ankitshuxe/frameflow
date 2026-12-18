//go:build windows

package wm

import (
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"frameflow/internal/config"
	"frameflow/internal/layout"
	"frameflow/internal/win32"
)

const (
	wmAppRetile       = win32.WM_USER + 10
	wmAppUpdateBorder = win32.WM_USER + 11
	wmAppTrayCallback = win32.WM_USER + 20
	wmAppQuit         = win32.WM_USER + 21
)

// Manager coordinates window tracking, tiling, hotkeys, and the border overlay.
type Manager struct {
	store *config.Store

	mu           sync.Mutex
	order        []win32.HWND
	lastTileTime time.Time
	retileTimer  *time.Timer
	isTiling     bool

	msgHwnd win32.HWND
	overlay *win32.BorderOverlay
	trayCb  func(msg uintptr, lparam uintptr)
	onQuit  func()

	readyCh chan struct{}
}

// NewManager creates a new Window Manager.
func NewManager(store *config.Store) *Manager {
	return &Manager{
		store:   store,
		readyCh: make(chan struct{}),
	}
}

// SetTrayHandler sets the callback invoked on tray icon events.
func (m *Manager) SetTrayHandler(fn func(msg uintptr, lparam uintptr)) {
	m.mu.Lock()
	m.trayCb = fn
	m.mu.Unlock()
}

// SetQuitHandler sets a callback invoked when WM_QUIT is requested.
func (m *Manager) SetQuitHandler(fn func()) {
	m.mu.Lock()
	m.onQuit = fn
	m.mu.Unlock()
}

// MsgHWND returns the hidden message-only window handle once Run has initialized.
func (m *Manager) MsgHWND() win32.HWND {
	<-m.readyCh
	return m.msgHwnd
}

// RequestRetile schedules a retile on the message-pump thread.
func (m *Manager) RequestRetile() {
	if m.msgHwnd != 0 {
		win32.PostMessage(m.msgHwnd, wmAppRetile, 0, 0)
	}
}

// RequestBorderUpdate refreshes the active border overlay without moving windows.
func (m *Manager) RequestBorderUpdate() {
	if m.msgHwnd != 0 {
		win32.PostMessage(m.msgHwnd, wmAppUpdateBorder, 0, 0)
	}
}

// Stop signals the Win32 message loop to exit cleanly.
func (m *Manager) Stop() {
	if m.msgHwnd != 0 {
		win32.PostMessage(m.msgHwnd, wmAppQuit, 0, 0)
	}
}

// ListOpenWindows returns currently visible manageable windows (for UI ignore-app picker).
func (m *Manager) ListOpenWindows() []WindowInfo {
	cfg := m.store.Get()
	var list []WindowInfo
	m.mu.Lock()
	tiledSet := make(map[win32.HWND]bool, len(m.order))
	for _, h := range m.order {
		tiledSet[h] = true
	}
	m.mu.Unlock()

	win32.EnumWindows(func(hwnd win32.HWND) bool {
		if !isBasicAppWindow(hwnd) {
			return true
		}
		_, pid := win32.GetWindowThreadProcessId(hwnd)
		proc := win32.GetProcessName(pid)
		if proc == "" {
			return true
		}
		title := win32.GetWindowText(hwnd)
		if title == "" {
			return true
		}
		list = append(list, WindowInfo{
			HWND:     uintptr(hwnd),
			Title:    title,
			Process:  proc,
			Tiled:    tiledSet[hwnd] && !cfg.IsIgnored(proc),
			Floating: cfg.IsFloating(proc),
		})
		return true
	})
	return list
}

// Run starts the Win32 message loop, event hooks, hotkeys, and overlay. Blocks until Stop().
func (m *Manager) Run(onReady func(hwnd uintptr)) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	win32.EnableDPIAwareness()

	inst := win32.GetModuleHandle()
	className := "FrameFlowMsgWindow"
	cn, _ := syscall.UTF16PtrFromString(className)

	wndProc := syscall.NewCallback(func(hwnd uintptr, msg uint32, wparam, lparam uintptr) uintptr {
		switch msg {
		case wmAppRetile:
			m.retileAll()
			return 0
		case wmAppUpdateBorder:
			m.updateOverlayAndStyles()
			return 0
		case wmAppTrayCallback:
			m.mu.Lock()
			cb := m.trayCb
			m.mu.Unlock()
			if cb != nil {
				cb(wparam, lparam)
			}
			return 0
		case win32.WM_COMMAND:
			m.mu.Lock()
			cb := m.trayCb
			m.mu.Unlock()
			if cb != nil {
				cb(wparam, lparam)
			}
			return 0
		case win32.WM_HOTKEY:
			m.handleHotkey(int32(wparam))
			return 0
		case wmAppQuit:
			m.cleanup()
			win32.PostQuitMessage(0)
			return 0
		case win32.WM_DESTROY:
			win32.PostQuitMessage(0)
			return 0
		}
		return win32.DefWindowProc(win32.HWND(hwnd), msg, wparam, lparam)
	})

	wc := win32.WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(win32.WNDCLASSEXW{})),
		LpfnWndProc:   wndProc,
		HInstance:     inst,
		LpszClassName: cn,
	}
	win32.RegisterClassEx(&wc)

	m.msgHwnd = win32.CreateWindowEx(0, className, "FrameFlow", 0, 0, 0, 0, 0, 0, 0, inst)
	m.overlay = win32.NewBorderOverlay()
	close(m.readyCh)

	if onReady != nil {
		onReady(uintptr(m.msgHwnd))
	}

	m.registerHotkeys()

	// Set up WinEventHook for window lifecycle & focus changes
	hookCb := syscall.NewCallback(func(hHook uintptr, event uint32, hwnd uintptr, idObject, idChild int32, eventThread, eventTime uint32) uintptr {
		if idObject != 0 || hwnd == 0 { // OBJID_WINDOW == 0
			return 0
		}
		switch event {
		case win32.EVENT_SYSTEM_FOREGROUND:
			m.updateOverlayAndStyles()
		case win32.EVENT_OBJECT_CREATE,
			win32.EVENT_OBJECT_DESTROY,
			win32.EVENT_OBJECT_SHOW,
			win32.EVENT_OBJECT_HIDE,
			win32.EVENT_SYSTEM_MINIMIZESTART,
			win32.EVENT_SYSTEM_MINIMIZEEND,
			win32.EVENT_SYSTEM_MOVESIZEEND:
			m.scheduleDebouncedRetile(90 * time.Millisecond)
		}
		return 0
	})

	h1 := win32.SetWinEventHook(win32.EVENT_SYSTEM_FOREGROUND, win32.EVENT_SYSTEM_MINIMIZEEND, hookCb)
	h2 := win32.SetWinEventHook(win32.EVENT_OBJECT_CREATE, win32.EVENT_OBJECT_HIDE, hookCb)
	defer func() {
		win32.UnhookWinEvent(h1)
		win32.UnhookWinEvent(h2)
	}()

	// Initial tile
	m.retileAll()

	var msg win32.MSG
	for {
		r := win32.GetMessage(&msg)
		if r <= 0 {
			break
		}
		win32.TranslateMessage(&msg)
		win32.DispatchMessage(&msg)
	}
}

func (m *Manager) cleanup() {
	m.unregisterHotkeys()
	if m.overlay != nil {
		m.overlay.Destroy()
	}
	if m.msgHwnd != 0 {
		win32.DestroyWindow(m.msgHwnd)
		m.msgHwnd = 0
	}
	m.mu.Lock()
	fn := m.onQuit
	m.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func (m *Manager) scheduleDebouncedRetile(delay time.Duration) {
	m.mu.Lock()
	if m.isTiling || time.Since(m.lastTileTime) < 120*time.Millisecond {
		m.mu.Unlock()
		return
	}
	if m.retileTimer != nil {
		m.retileTimer.Stop()
	}
	m.retileTimer = time.AfterFunc(delay, func() {
		m.RequestRetile()
	})
	m.mu.Unlock()
}

func (m *Manager) registerHotkeys() {
	altShift := uint32(win32.MOD_ALT | win32.MOD_SHIFT | win32.MOD_NOREPEAT)
	win32.RegisterHotKey(m.msgHwnd, 1, altShift, 'T')
	win32.RegisterHotKey(m.msgHwnd, 2, altShift, 'R')
	win32.RegisterHotKey(m.msgHwnd, 3, altShift, win32.VK_SPACE)
	win32.RegisterHotKey(m.msgHwnd, 4, altShift, '2')
	win32.RegisterHotKey(m.msgHwnd, 5, altShift, '3')
	win32.RegisterHotKey(m.msgHwnd, 6, altShift, '4')
	win32.RegisterHotKey(m.msgHwnd, 7, altShift, win32.VK_LEFT)
	win32.RegisterHotKey(m.msgHwnd, 8, altShift, win32.VK_RIGHT)
	win32.RegisterHotKey(m.msgHwnd, 9, altShift, win32.VK_UP)
	win32.RegisterHotKey(m.msgHwnd, 10, altShift, win32.VK_DOWN)
	win32.RegisterHotKey(m.msgHwnd, 11, altShift, 'F')
}

func (m *Manager) unregisterHotkeys() {
	for id := int32(1); id <= 11; id++ {
		win32.UnregisterHotKey(m.msgHwnd, id)
	}
}

func (m *Manager) handleHotkey(id int32) {
	cfg := m.store.Get()
	switch id {
	case 1: // Alt+Shift+T: Toggle tiling
		cfg.Enabled = !cfg.Enabled
		_ = m.store.Update(cfg, true)
		m.retileAll()
	case 2: // Alt+Shift+R: Retile
		m.retileAll()
	case 3: // Alt+Shift+Space: Cycle layout style
		styles := []string{"auto", "master-stack", "columns", "rows"}
		next := styles[0]
		for i, s := range styles {
			if s == cfg.LayoutStyle {
				next = styles[(i+1)%len(styles)]
				break
			}
		}
		cfg.LayoutStyle = next
		_ = m.store.Update(cfg, true)
		m.retileAll()
	case 4, 5, 6: // Alt+Shift+2/3/4: Set MaxWindows
		cfg.MaxWindows = int(id - 2)
		_ = m.store.Update(cfg, true)
		m.retileAll()
	case 7: // Alt+Shift+Left: Focus prev
		m.cycleFocus(-1)
	case 8: // Alt+Shift+Right: Focus next
		m.cycleFocus(1)
	case 9: // Alt+Shift+Up: Swap focused with prev
		m.swapFocused(-1)
	case 10: // Alt+Shift+Down: Swap focused with next
		m.swapFocused(1)
	case 11: // Alt+Shift+F: Toggle float for focused app
		m.toggleFocusedFloat()
	}
}

func (m *Manager) toggleFocusedFloat() {
	fg := win32.GetForegroundWindow()
	if fg == 0 || !isBasicAppWindow(fg) {
		return
	}
	_, pid := win32.GetWindowThreadProcessId(fg)
	proc := win32.GetProcessName(pid)
	if proc == "" {
		return
	}
	nowFloating, _ := m.store.ToggleFloatApp(proc)
	if nowFloating {
		// Center the newly floated window nicely at 72% of its monitor work area
		if mon := win32.MonitorFromWindow(fg); mon != 0 {
			if mi, ok := win32.GetMonitorInfo(mon); ok {
				w := int32(float64(mi.RcWork.Width()) * 0.72)
				h := int32(float64(mi.RcWork.Height()) * 0.75)
				x := mi.RcWork.Left + (mi.RcWork.Width()-w)/2
				y := mi.RcWork.Top + (mi.RcWork.Height()-h)/2
				win32.SetWindowPos(fg, 0, x, y, w, h, win32.SWP_NOZORDER|win32.SWP_NOACTIVATE)
			}
		}
	}
	m.retileAll()
}

func (m *Manager) cycleFocus(delta int) {
	fg := win32.GetForegroundWindow()
	m.mu.Lock()
	order := append([]win32.HWND(nil), m.order...)
	m.mu.Unlock()
	if len(order) == 0 {
		return
	}
	idx := 0
	for i, h := range order {
		if h == fg {
			idx = (i + delta + len(order)) % len(order)
			break
		}
	}
	win32.SetForegroundWindow(order[idx])
}

func (m *Manager) swapFocused(delta int) {
	fg := win32.GetForegroundWindow()
	m.mu.Lock()
	if len(m.order) >= 2 {
		for i, h := range m.order {
			if h == fg {
				j := (i + delta + len(m.order)) % len(m.order)
				m.order[i], m.order[j] = m.order[j], m.order[i]
				break
			}
		}
	}
	m.mu.Unlock()
	m.retileAll()
}

func (m *Manager) retileAll() {
	cfg := m.store.Get()
	if !cfg.Enabled {
		if m.overlay != nil {
			m.overlay.Hide()
		}
		return
	}

	m.mu.Lock()
	if m.isTiling {
		m.mu.Unlock()
		return
	}
	m.isTiling = true
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		m.isTiling = false
		m.lastTileTime = time.Now()
		m.mu.Unlock()
	}()

	// Discover current manageable windows
	discovered := make(map[win32.HWND]bool)
	var discoveredList []win32.HWND
	win32.EnumWindows(func(hwnd win32.HWND) bool {
		if isManageableWindow(hwnd, cfg) {
			discovered[hwnd] = true
			discoveredList = append(discoveredList, hwnd)
		}
		return true
	})

	// Reconcile m.order: keep existing windows in order, append new ones
	m.mu.Lock()
	var nextOrder []win32.HWND
	seen := make(map[win32.HWND]bool)
	for _, h := range m.order {
		if discovered[h] && !seen[h] {
			nextOrder = append(nextOrder, h)
			seen[h] = true
		}
	}
	for _, h := range discoveredList {
		if !seen[h] {
			nextOrder = append(nextOrder, h)
			seen[h] = true
		}
	}
	m.order = nextOrder
	m.mu.Unlock()

	// Group windows by monitor
	byMonitor := make(map[win32.HMONITOR][]win32.HWND)
	for _, h := range nextOrder {
		mon := win32.MonitorFromWindow(h)
		if mon != 0 {
			byMonitor[mon] = append(byMonitor[mon], h)
		}
	}

	fg := win32.GetForegroundWindow()
	cornerPref := cornerPrefFromConfig(cfg.CornerRadius)

	for mon, wins := range byMonitor {
		mi, ok := win32.GetMonitorInfo(mon)
		if !ok {
			continue
		}
		// Ensure foreground window on this monitor is included in the tiled set (up to MaxWindows)
		if len(wins) > cfg.MaxWindows {
			fgIdx := -1
			for i, h := range wins {
				if h == fg {
					fgIdx = i
					break
				}
			}
			if fgIdx >= cfg.MaxWindows {
				// Swap foreground window into last visible slot
				wins[cfg.MaxWindows-1], wins[fgIdx] = wins[fgIdx], wins[cfg.MaxWindows-1]
			}
			wins = wins[:cfg.MaxWindows]
		}

		workArea := layout.Rect{
			X: int(mi.RcWork.Left),
			Y: int(mi.RcWork.Top),
			W: int(mi.RcWork.Width()),
			H: int(mi.RcWork.Height()),
		}
		rects := layout.Compute(workArea, len(wins), cfg.MaxWindows, cfg.LayoutStyle, cfg.OuterPadding, cfg.InnerGap)

		for i, hwnd := range wins {
			if i >= len(rects) {
				break
			}
			target := rects[i]
			snapWindow(hwnd, target, cornerPref, cfg, hwnd == fg)
		}
	}

	m.updateOverlayAndStyles()
}

func (m *Manager) updateOverlayAndStyles() {
	cfg := m.store.Get()
	if !cfg.Enabled || !cfg.Border.Enabled {
		if m.overlay != nil {
			m.overlay.Hide()
		}
		return
	}

	fg := win32.GetForegroundWindow()
	if fg == 0 || !isManageableWindow(fg, cfg) {
		if m.overlay != nil {
			m.overlay.Hide()
		}
		return
	}

	// Only draw border around tiled windows
	m.mu.Lock()
	isTracked := false
	for _, h := range m.order {
		if h == fg {
			isTracked = true
			break
		}
	}
	m.mu.Unlock()

	if !isTracked {
		if m.overlay != nil {
			m.overlay.Hide()
		}
		return
	}

	rect, ok := win32.GetExtendedFrameBounds(fg)
	if !ok {
		rect, ok = win32.GetWindowRect(fg)
	}
	if !ok || rect.Width() <= 0 || rect.Height() <= 0 {
		if m.overlay != nil {
			m.overlay.Hide()
		}
		return
	}

	if m.overlay != nil {
		m.overlay.Update(rect, cfg.Border.Width, cfg.Border.Radius, cfg.Border.Color)
	}
}

func snapWindow(hwnd win32.HWND, target layout.Rect, cornerPref uint32, cfg config.Config, isFocused bool) {
	if win32.IsZoomed(hwnd) {
		win32.ShowWindow(hwnd, win32.SW_RESTORE)
	}

	win32.SetWindowCornerPreference(hwnd, cornerPref)
	if cfg.Border.Enabled {
		if isFocused {
			win32.SetWindowBorderColor(hwnd, win32.ParseHexColorToCOLORREF(cfg.Border.Color))
		} else {
			win32.SetWindowBorderColor(hwnd, win32.ParseHexColorToCOLORREF(cfg.Border.InactiveColor))
		}
	} else {
		win32.SetWindowBorderColor(hwnd, win32.DWMWA_COLOR_DEFAULT)
	}

	// Compensate for invisible DWM drop-shadow borders
	x, y, w, h := int32(target.X), int32(target.Y), int32(target.W), int32(target.H)
	wr, ok1 := win32.GetWindowRect(hwnd)
	ext, ok2 := win32.GetExtendedFrameBounds(hwnd)
	if ok1 && ok2 {
		leftMargin := ext.Left - wr.Left
		topMargin := ext.Top - wr.Top
		rightMargin := wr.Right - ext.Right
		bottomMargin := wr.Bottom - ext.Bottom

		x -= leftMargin
		y -= topMargin
		w += leftMargin + rightMargin
		h += topMargin + bottomMargin
	}

	win32.SetWindowPos(hwnd, 0, x, y, w, h, win32.SWP_NOZORDER|win32.SWP_NOACTIVATE)
}

func cornerPrefFromConfig(s string) uint32 {
	switch s {
	case "none":
		return win32.DWMWCP_DONOTROUND
	case "small":
		return win32.DWMWCP_ROUNDSMALL
	case "round":
		return win32.DWMWCP_ROUND
	default:
		return win32.DWMWCP_DEFAULT
	}
}

func isBasicAppWindow(hwnd win32.HWND) bool {
	if !win32.IsWindow(hwnd) || !win32.IsWindowVisible(hwnd) || win32.IsIconic(hwnd) {
		return false
	}
	if win32.IsWindowCloaked(hwnd) {
		return false
	}
	if win32.GetOwner(hwnd) != 0 {
		return false
	}

	style := win32.GetWindowLongPtr(hwnd, win32.GWL_STYLE)
	exStyle := win32.GetWindowLongPtr(hwnd, win32.GWL_EXSTYLE)

	if style&win32.WS_CHILD != 0 {
		return false
	}
	if exStyle&win32.WS_EX_TOOLWINDOW != 0 && exStyle&win32.WS_EX_APPWINDOW == 0 {
		return false
	}
	if style&win32.WS_CAPTION == 0 && style&win32.WS_THICKFRAME == 0 {
		return false
	}

	cls := win32.GetClassName(hwnd)
	switch cls {
	case "Shell_TrayWnd", "Shell_SecondaryTrayWnd", "Progman", "WorkerW",
		"Windows.UI.Core.CoreWindow", "FrameFlowBorderOverlay", "FrameFlowMsgWindow":
		return false
	}
	if strings.HasPrefix(cls, "HwndWrapper[") && win32.GetWindowText(hwnd) == "" {
		return false
	}
	return true
}

func isManageableWindow(hwnd win32.HWND, cfg config.Config) bool {
	if !isBasicAppWindow(hwnd) {
		return false
	}
	if win32.GetWindowText(hwnd) == "" {
		return false
	}
	_, pid := win32.GetWindowThreadProcessId(hwnd)
	proc := win32.GetProcessName(pid)
	if proc == "" || cfg.IsIgnored(proc) {
		return false
	}
	return true
}
