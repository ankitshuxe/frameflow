package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"frameflow/internal/autostart"
	"frameflow/internal/config"
	"frameflow/internal/tray"
	"frameflow/internal/ui"
	"frameflow/internal/wm"
)

func main() {
	openSettings := flag.Bool("settings", false, "Open the Settings UI on launch")
	enableBoot := flag.Bool("enable-autostart", false, "Register FrameFlow to start on Windows boot and exit")
	disableBoot := flag.Bool("disable-autostart", false, "Remove FrameFlow from Windows boot and exit")
	configPath := flag.String("config", "", "Custom path to config.json")
	flag.Parse()

	if *enableBoot {
		if err := autostart.SetEnabled(true); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to enable autostart: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("FrameFlow will now start automatically on boot.")
		return
	}
	if *disableBoot {
		if err := autostart.SetEnabled(false); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to disable autostart: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("FrameFlow removed from boot autostart.")
		return
	}

	store, err := config.NewStore(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Config load error (using defaults): %v\n", err)
	}

	// Sync autostart registry if config says true on first run
	if store.Get().AutoStart && !autostart.IsEnabled() {
		_ = autostart.SetEnabled(true)
	}

	mgr := wm.NewManager(store)
	srv := ui.NewServer(store, mgr)
	if err := srv.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to start settings server: %v\n", err)
	}
	defer srv.Stop()

	var tr *tray.Tray

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigCh
		mgr.Stop()
	}()

	mgr.SetQuitHandler(func() {
		if tr != nil {
			tr.Remove()
		}
	})

	mgr.Run(func(hwnd uintptr) {
		tr = tray.New(
			hwnd,
			store,
			func() { mgr.RequestRetile() },
			func() { srv.OpenPopup() },
			func() { srv.Open() },
			func() { mgr.Stop() },
		)
		mgr.SetTrayHandler(tr.HandleMessage)
		tr.Show()

		if *openSettings {
			srv.Open()
		}
	})
}
