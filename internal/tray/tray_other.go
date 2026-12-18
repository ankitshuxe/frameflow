//go:build !windows

package tray

import "frameflow/internal/config"

// Tray is a no-op stub on Linux and macOS (settings are accessed via the web UI or CLI).
type Tray struct{}

func New(_ uintptr, _ *config.Store, _, _, _, _ func()) *Tray {
	return &Tray{}
}

func (t *Tray) Show()                     {}
func (t *Tray) Remove()                   {}
func (t *Tray) HandleMessage(_, _ uintptr) {}
