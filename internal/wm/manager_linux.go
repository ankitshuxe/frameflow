//go:build linux

package wm

import (
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"frameflow/internal/config"
	"frameflow/internal/layout"
)

// Manager manages window tiling on Linux (X11 via wmctrl).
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
	wins := listLinuxWindows(cfg, false)
	out := make([]WindowInfo, 0, len(wins))
	tiledCount := 0
	for i, w := range wins {
		isFloat := cfg.IsFloating(w.class)
		tiled := !isFloat && tiledCount < cfg.MaxWindows
		if !isFloat {
			tiledCount++
		}
		out = append(out, WindowInfo{
			HWND:     uintptr(i + 1),
			Title:    w.title,
			Process:  w.class,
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

	ticker := time.NewTicker(900 * time.Millisecond)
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

type linuxWin struct {
	id    string
	class string
	title string
}

func (m *Manager) retileAll() {
	cfg := m.store.Get()
	if !cfg.Enabled {
		return
	}
	wa, ok := getLinuxWorkArea()
	if !ok {
		return
	}
	wins := listLinuxWindows(cfg, true)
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
		// Remove maximized state before positioning
		_ = exec.Command("wmctrl", "-i", "-r", w.id, "-b", "remove,maximized_vert,maximized_horz").Run()
		geom := "0," + strconv.Itoa(r.X) + "," + strconv.Itoa(r.Y) + "," + strconv.Itoa(r.W) + "," + strconv.Itoa(r.H)
		_ = exec.Command("wmctrl", "-i", "-r", w.id, "-e", geom).Run()
	}
}

func getLinuxWorkArea() (layout.Rect, bool) {
	out, err := exec.Command("wmctrl", "-d").Output()
	if err != nil {
		return layout.Rect{}, false
	}
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.Contains(line, "*") {
			continue
		}
		// Format: 0  * DG: 1920x1080  VP: 0,0  WA: 0,27 1920x1053  Workspace 1
		idx := strings.Index(line, "WA:")
		if idx == -1 {
			continue
		}
		fields := strings.Fields(line[idx+3:])
		if len(fields) < 2 {
			continue
		}
		xy := strings.Split(fields[0], ",")
		wh := strings.Split(fields[1], "x")
		if len(xy) != 2 || len(wh) != 2 {
			continue
		}
		x, _ := strconv.Atoi(xy[0])
		y, _ := strconv.Atoi(xy[1])
		w, _ := strconv.Atoi(wh[0])
		h, _ := strconv.Atoi(wh[1])
		if w > 0 && h > 0 {
			return layout.Rect{X: x, Y: y, W: w, H: h}, true
		}
	}
	return layout.Rect{}, false
}

func listLinuxWindows(cfg config.Config, excludeFloating bool) []linuxWin {
	out, err := exec.Command("wmctrl", "-l", "-x").Output()
	if err != nil {
		return nil
	}
	var res []linuxWin
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		// fields[0]=id, fields[1]=desktop (-1 is sticky/panel), fields[2]=wm_class
		if fields[1] == "-1" {
			continue
		}
		cls := fields[2]
		if cfg.IsSystemIgnored(cls) || (excludeFloating && cfg.IsFloating(cls)) {
			continue
		}
		title := strings.Join(fields[4:], " ")
		res = append(res, linuxWin{id: fields[0], class: cls, title: title})
	}
	return res
}
