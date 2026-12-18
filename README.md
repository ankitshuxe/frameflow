# FrameFlow

A lightweight, zero-dependency, Komorebi-inspired tiling window manager that automatically snaps open windows into clean layouts (**max 2, 3, or 4 windows**) with live-adjustable **padding, gaps, corner radii, active borders, per-app floating toggles, and boot autostart**.

## Supported Platforms
- **Windows 8 / 8.1 / 10 / 11 / 11+**: Native Win32 (`SetWinEventHook`, `RegisterHotKey`, `Shell_NotifyIconW`), Per-Monitor DPI awareness (with Win8 fallback), DWM extended frame bounds compensation, Windows 11 corner radius (`DwmSetWindowAttribute`), and a pure-Go anti-aliased rounded active-border overlay that works across Windows 8–11+.
- **Linux (X11)**: Uses `wmctrl` (`sudo apt install wmctrl` / `pacman -S wmctrl`) and XDG autostart (`~/.config/autostart/frameflow.desktop`).
- **macOS**: Uses Accessibility / AppleScript (`System Events`) and LaunchAgents (`~/Library/LaunchAgents/com.frameflow.agent.plist`). Grant Accessibility permission to your terminal/binary in *System Settings → Privacy & Security → Accessibility*.

## Build & Run

```powershell
# Windows (no console window)
go build -ldflags "-H=windowsgui" -o FrameFlow.exe ./cmd/frameflow

# Launch and open Settings UI
.\FrameFlow.exe --settings

# Enable / disable start on boot from CLI
.\FrameFlow.exe --enable-autostart
.\FrameFlow.exe --disable-autostart
```

```bash
# Linux / macOS
go build -o frameflow ./cmd/frameflow
./frameflow --settings
```

## Keyboard Shortcuts (Windows)
- `Alt + Shift + T` — Toggle tiling on/off
- `Alt + Shift + F` — Toggle float / auto-snap for focused app (e.g. Spotify)
- `Alt + Shift + R` — Force retile all monitors
- `Alt + Shift + Space` — Cycle layout style (`auto` → `master-stack` → `columns` → `rows`)
- `Alt + Shift + 2 / 3 / 4` — Set max snapped windows (2, 3, or 4)
- `Alt + Shift + Left / Right` — Focus previous / next window
- `Alt + Shift + Up / Down` — Swap focused window order

## Config Location
- **Windows**: `%APPDATA%\FrameFlow\config.json`
- **Linux**: `~/.config/FrameFlow/config.json`
- **macOS**: `~/Library/Application Support/FrameFlow/config.json`
