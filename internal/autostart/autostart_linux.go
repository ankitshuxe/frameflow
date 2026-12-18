//go:build linux

package autostart

import (
	"fmt"
	"os"
	"path/filepath"
)

func desktopFilePath() (string, error) {
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfgDir, "autostart", "frameflow.desktop"), nil
}

// IsEnabled checks if the XDG autostart .desktop entry exists.
func IsEnabled() bool {
	p, err := desktopFilePath()
	if err != nil {
		return false
	}
	_, err = os.Stat(p)
	return err == nil
}

// SetEnabled creates or removes ~/.config/autostart/snaplayout.desktop.
func SetEnabled(enable bool) error {
	p, err := desktopFilePath()
	if err != nil {
		return err
	}
	if !enable {
		err := os.Remove(p)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	content := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=FrameFlow
Comment=Komorebi-style Tiling Window Manager
Exec="%s"
Terminal=false
X-GNOME-Autostart-enabled=true
`, exe)
	return os.WriteFile(p, []byte(content), 0o644)
}
