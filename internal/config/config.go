package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Padding defines outer screen margins in pixels.
type Padding struct {
	Top    int `json:"top"`
	Right  int `json:"right"`
	Bottom int `json:"bottom"`
	Left   int `json:"left"`
}

// BorderConfig controls the active window border (DWM + overlay).
type BorderConfig struct {
	Enabled       bool   `json:"enabled"`
	Width         int    `json:"width"`
	Color         string `json:"color"`         // Hex e.g. "#38BDF8"
	InactiveColor string `json:"inactiveColor"` // Optional DWM inactive color
	Radius        int    `json:"radius"`        // Overlay corner radius in px
}

// Preset stores a named, switchable layout configuration.
type Preset struct {
	Name         string       `json:"name"`
	MaxWindows   int          `json:"maxWindows"`
	LayoutStyle  string       `json:"layoutStyle"`
	OuterPadding Padding      `json:"outerPadding"`
	InnerGap     int          `json:"innerGap"`
	CornerRadius string       `json:"cornerRadius"`
	Border       BorderConfig `json:"border"`
}

// Config holds all user-adjustable settings for FrameFlow.
type Config struct {
	Enabled      bool         `json:"enabled"`
	MaxWindows   int          `json:"maxWindows"`   // 2, 3, or 4
	LayoutStyle  string       `json:"layoutStyle"`  // "auto", "master-stack", "columns", "rows"
	OuterPadding Padding      `json:"outerPadding"` // Screen edge padding
	InnerGap     int          `json:"innerGap"`     // Gap between tiled windows
	CornerRadius string       `json:"cornerRadius"` // "default", "none", "small", "round"
	Border       BorderConfig `json:"border"`
	AutoStart    bool         `json:"autoStart"`
	IgnoreApps   []string     `json:"ignoreApps"`
	FloatApps    []string     `json:"floatApps"` // User-toggled apps excluded from auto-snap (e.g. Spotify.exe)
	Presets      []Preset     `json:"presets"`
	SettingsPort int          `json:"settingsPort"`
}

// DefaultConfig returns a sensible Komorebi-inspired default configuration.
func DefaultConfig() Config {
	return Config{
		Enabled:     true,
		MaxWindows:  4,
		LayoutStyle: "auto",
		OuterPadding: Padding{
			Top:    12,
			Right:  12,
			Bottom: 12,
			Left:   12,
		},
		InnerGap:     12,
		CornerRadius: "round",
		Border: BorderConfig{
			Enabled:       true,
			Width:         3,
			Color:         "#38BDF8",
			InactiveColor: "#334155",
			Radius:        10,
		},
		AutoStart: false,
		IgnoreApps: []string{
			"Taskmgr.exe",
			"SnippingTool.exe",
			"ScreenClippingHost.exe",
			"CalculatorApp.exe",
			"SearchHost.exe",
			"ShellExperienceHost.exe",
			"StartMenuExperienceHost.exe",
			"LockApp.exe",
			"SystemSettings.exe",
			"ApplicationFrameHost.exe",
		},
		FloatApps: []string{
			"Spotify.exe",
		},
		Presets: []Preset{
			{
				Name:         "Coding (3-Split)",
				MaxWindows:   3,
				LayoutStyle:  "master-stack",
				OuterPadding: Padding{Top: 12, Right: 12, Bottom: 12, Left: 12},
				InnerGap:     12,
				CornerRadius: "round",
				Border:       BorderConfig{Enabled: true, Width: 3, Color: "#38BDF8", InactiveColor: "#334155", Radius: 10},
			},
			{
				Name:         "Focus (2-Split)",
				MaxWindows:   2,
				LayoutStyle:  "auto",
				OuterPadding: Padding{Top: 20, Right: 20, Bottom: 20, Left: 20},
				InnerGap:     16,
				CornerRadius: "round",
				Border:       BorderConfig{Enabled: true, Width: 3, Color: "#A78BFA", InactiveColor: "#334155", Radius: 12},
			},
			{
				Name:         "Quad Grid (4)",
				MaxWindows:   4,
				LayoutStyle:  "auto",
				OuterPadding: Padding{Top: 8, Right: 8, Bottom: 8, Left: 8},
				InnerGap:     8,
				CornerRadius: "small",
				Border:       BorderConfig{Enabled: true, Width: 2, Color: "#34D399", InactiveColor: "#334155", Radius: 8},
			},
		},
		SettingsPort: 47832,
	}
}

// Normalize clamps out-of-range values to valid bounds.
func (c *Config) Normalize() {
	if c.MaxWindows < 2 {
		c.MaxWindows = 2
	} else if c.MaxWindows > 4 {
		c.MaxWindows = 4
	}

	switch c.LayoutStyle {
	case "auto", "master-stack", "columns", "rows":
	default:
		c.LayoutStyle = "auto"
	}

	clamp := func(v, min, max int) int {
		if v < min {
			return min
		}
		if v > max {
			return max
		}
		return v
	}

	c.OuterPadding.Top = clamp(c.OuterPadding.Top, 0, 120)
	c.OuterPadding.Right = clamp(c.OuterPadding.Right, 0, 120)
	c.OuterPadding.Bottom = clamp(c.OuterPadding.Bottom, 0, 120)
	c.OuterPadding.Left = clamp(c.OuterPadding.Left, 0, 120)
	c.InnerGap = clamp(c.InnerGap, 0, 80)

	switch c.CornerRadius {
	case "default", "none", "small", "round":
	default:
		c.CornerRadius = "round"
	}

	c.Border.Width = clamp(c.Border.Width, 1, 16)
	c.Border.Radius = clamp(c.Border.Radius, 0, 32)
	if !strings.HasPrefix(c.Border.Color, "#") || len(c.Border.Color) != 7 {
		c.Border.Color = "#38BDF8"
	}
	if !strings.HasPrefix(c.Border.InactiveColor, "#") || len(c.Border.InactiveColor) != 7 {
		c.Border.InactiveColor = "#334155"
	}
	if c.SettingsPort <= 0 || c.SettingsPort > 65535 {
		c.SettingsPort = 47832
	}
}

// Store manages thread-safe loading and saving of Config.
type Store struct {
	mu   sync.RWMutex
	path string
	cfg  Config
}

// DefaultConfigPath returns the OS-appropriate config path
// (%APPDATA%\FrameFlow\config.json on Windows, ~/.config/FrameFlow/config.json on Linux,
// ~/Library/Application Support/FrameFlow/config.json on macOS).
func DefaultConfigPath() string {
	dir, err := os.UserConfigDir()
	if err == nil && dir != "" {
		return filepath.Join(dir, "FrameFlow", "config.json")
	}
	exe, err := os.Executable()
	if err == nil {
		return filepath.Join(filepath.Dir(exe), "config.json")
	}
	return "config.json"
}

// NewStore loads config from path or creates it with defaults if missing.
func NewStore(path string) (*Store, error) {
	if path == "" {
		path = DefaultConfigPath()
	}
	s := &Store{
		path: path,
		cfg:  DefaultConfig(),
	}
	if err := s.Load(); err != nil {
		if os.IsNotExist(err) {
			s.cfg.Normalize()
			_ = s.Save()
			return s, nil
		}
		return s, err
	}
	return s, nil
}

// Path returns the config file path.
func (s *Store) Path() string {
	return s.path
}

// Get returns a copy of the current configuration.
func (s *Store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := s.cfg
	cp.IgnoreApps = append([]string(nil), s.cfg.IgnoreApps...)
	cp.FloatApps = append([]string(nil), s.cfg.FloatApps...)
	cp.Presets = append([]Preset(nil), s.cfg.Presets...)
	return cp
}

// Update replaces the current configuration, normalizes it, and saves it if persist is true.
func (s *Store) Update(cfg Config, persist bool) error {
	cfg.Normalize()
	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()
	if persist {
		return s.Save()
	}
	return nil
}

// Load reads configuration from disk.
func (s *Store) Load() error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return err
	}
	cfg := DefaultConfig()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return err
	}
	cfg.Normalize()
	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()
	return nil
}

// Save writes the current configuration to disk.
func (s *Store) Save() error {
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()

	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0o644)
}

// IsIgnored checks if a process name (case-insensitive) is in IgnoreApps or FloatApps.
func (c Config) IsIgnored(procName string) bool {
	return c.IsSystemIgnored(procName) || c.IsFloating(procName)
}

// IsSystemIgnored checks if a process name is in IgnoreApps.
func (c Config) IsSystemIgnored(procName string) bool {
	for _, app := range c.IgnoreApps {
		if strings.EqualFold(strings.TrimSpace(app), procName) {
			return true
		}
	}
	return false
}

// IsFloating checks if a process name is in FloatApps.
func (c Config) IsFloating(procName string) bool {
	for _, app := range c.FloatApps {
		if strings.EqualFold(strings.TrimSpace(app), procName) {
			return true
		}
	}
	return false
}

// ToggleFloatApp adds or removes procName from FloatApps and persists the change.
// Returns true if procName is now floating, false if it is now auto-snapped.
func (s *Store) ToggleFloatApp(procName string) (bool, error) {
	procName = strings.TrimSpace(procName)
	if procName == "" {
		return false, nil
	}
	s.mu.Lock()
	idx := -1
	for i, a := range s.cfg.FloatApps {
		if strings.EqualFold(strings.TrimSpace(a), procName) {
			idx = i
			break
		}
	}
	nowFloating := false
	if idx >= 0 {
		s.cfg.FloatApps = append(s.cfg.FloatApps[:idx], s.cfg.FloatApps[idx+1:]...)
	} else {
		s.cfg.FloatApps = append(s.cfg.FloatApps, procName)
		nowFloating = true
	}
	s.mu.Unlock()
	return nowFloating, s.Save()
}
