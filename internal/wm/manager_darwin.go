//go:build darwin

package wm

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"frameflow/internal/config"
	"frameflow/internal/layout"
)

// Manager manages window tiling on macOS via AppleScript (System Events).
type Manager struct {
	store    *config.Store
	mu       sync.Mutex
	retileCh chan struct{}
	stopCh   chan struct{}
	onQuit   func()
}

func NewManager(store *config.Store) *Manager {
	return &Manager{
		store:    store,
		retileCh: make(chan struct{}, 4),
		stopCh:   make(chan struct{}),
	}
}

func (m *Manager) SetTrayHandler(_ func(msg uintptr, lparam uintptr)) {}

func (m *Manager) SetQuitHandler(fn func()) {
	m.mu.Lock()
	m.onQuit = fn
	m.mu.Unlock()
}

func (m *Manager) RequestRetile() {
	select {
	case m.retileCh <- struct{}{}:
	default:
	}
}

func (m *Manager) Stop() {
	select {
	case <-m.stopCh:
	default:
		close(m.stopCh)
	}
}

func (m *Manager) ListOpenWindows() []WindowInfo {
	cfg := m.store.Get()
	wins := listMacWindows(cfg, false)
	out := make([]WindowInfo, 0, len(wins))
	tiledCount := 0
	for i, w := range wins {
		isFloat := cfg.IsFloating(w.app)
		tiled := !isFloat && tiledCount < cfg.MaxWindows
		if !isFloat {
			tiledCount++
		}
		out = append(out, WindowInfo{
			HWND:     uintptr(i + 1),
			Title:    w.title,
			Process:  w.app,
			Tiled:    tiled,
			Floating: isFloat,
		})
	}
	return out
}

func (m *Manager) Run(onReady func(hwnd uintptr)) {
	if onReady != nil {
		onReady(0)
	}
	m.retileAll()

	ticker := time.NewTicker(1200 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-m.stopCh:
			m.mu.Lock()
			fn := m.onQuit
			m.mu.Unlock()
			if fn != nil {
				fn()
			}
			return
		case <-m.retileCh:
			m.retileAll()
		case <-ticker.C:
			m.retileAll()
		}
	}
}

type macWin struct {
	app   string
	title string
}

func (m *Manager) retileAll() {
	cfg := m.store.Get()
	if !cfg.Enabled {
		return
	}
	wa, ok := getMacWorkArea()
	if !ok {
		return
	}
	wins := listMacWindows(cfg, true)
	if len(wins) == 0 {
		return
	}
	if len(wins) > cfg.MaxWindows {
		wins = wins[:cfg.MaxWindows]
	}

	rects := layout.Compute(wa, len(wins), cfg.MaxWindows, cfg.LayoutStyle, cfg.OuterPadding, cfg.InnerGap)
	for i, w := range wins {
		if i >= len(rects) {
			break
		}
		r := rects[i]
		script := fmt.Sprintf(`tell application "System Events" to tell process %q
	if (count of windows) > 0 then
		set position of window 1 to {%d, %d}
		set size of window 1 to {%d, %d}
	end if
end tell`, w.app, r.X, r.Y, r.W, r.H)
		_ = exec.Command("osascript", "-e", script).Run()
	}
}

func getMacWorkArea() (layout.Rect, bool) {
	out, err := exec.Command("osascript", "-e", `tell application "Finder" to get bounds of window of desktop`).Output()
	if err != nil {
		return layout.Rect{}, false
	}
	parts := strings.Split(strings.TrimSpace(string(out)), ",")
	if len(parts) != 4 {
		return layout.Rect{}, false
	}
	x1, _ := strconv.Atoi(strings.TrimSpace(parts[0]))
	y1, _ := strconv.Atoi(strings.TrimSpace(parts[1]))
	x2, _ := strconv.Atoi(strings.TrimSpace(parts[2]))
	y2, _ := strconv.Atoi(strings.TrimSpace(parts[3]))
	// Reserve 25px top menu bar height
	const menuBar = 25
	if y1 < menuBar {
		y1 = menuBar
	}
	w := x2 - x1
	h := y2 - y1
	if w <= 0 || h <= 0 {
		return layout.Rect{}, false
	}
	return layout.Rect{X: x1, Y: y1, W: w, H: h}, true
}

func listMacWindows(cfg config.Config, excludeFloating bool) []macWin {
	script := `tell application "System Events"
	set out to ""
	repeat with p in (every application process whose visible is true)
		try
			if (count of windows of p) > 0 then
				set out to out & (name of p) & "|||" & (name of window 1 of p) & "\n"
			end if
		end try
	end repeat
	return out
end tell`
	out, err := exec.Command("osascript", "-e", script).Output()
	if err != nil {
		return nil
	}
	var res []macWin
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "|||", 2)
		app := parts[0]
		title := ""
		if len(parts) == 2 {
			title = parts[1]
		}
		if cfg.IsSystemIgnored(app) || (excludeFloating && cfg.IsFloating(app)) {
			continue
		}
		res = append(res, macWin{app: app, title: title})
	}
	return res
}
