package main

import (
	"fmt"
	"sync"

	"fyne.io/systray"
)

var (
	mToggleItem *systray.MenuItem
	pauseMu     sync.Mutex
	pausedState bool
)

// togglePause flips the recording pause state. It is safe to call from any
// goroutine (tray loop, hotkey, or the main window sidebar) and keeps the
// shared state, the recorder, the tray icon and the open window in sync.
func togglePause() {
	pauseMu.Lock()
	pausedState = !pausedState
	p := pausedState
	pauseMu.Unlock()

	pauseCh <- struct{}{}

	if p {
		if mToggleItem != nil {
			mToggleItem.SetTitle("Fortsetzen")
		}
		systray.SetIcon(iconPausedPNG)
		systray.SetTooltip("Session Recorder - Pausiert")
	} else {
		if mToggleItem != nil {
			mToggleItem.SetTitle("Pausieren")
		}
		systray.SetIcon(iconRecordingPNG)
	}

	// Redraw the main window (if open) so the sidebar reflects the new state
	// even when the toggle came from the tray or the global hotkey.
	mainWinMu.Lock()
	if mainWin != nil {
		mainWin.Invalidate()
	}
	mainWinMu.Unlock()
}

func isPaused() bool {
	pauseMu.Lock()
	defer pauseMu.Unlock()
	return pausedState
}

func onReady() {
	systray.SetIcon(iconRecordingPNG)
	systray.SetTitle("Session Recorder")
	systray.SetTooltip("Session Recorder")

	mStatus := systray.AddMenuItem("Startet...", "")
	mStatus.Disable()
	systray.AddSeparator()
	mSettings := systray.AddMenuItem("Einstellungen...", "")
	mLogs := systray.AddMenuItem("Logs...", "")
	mGallery := systray.AddMenuItem("Galerie...", "")
	mStats := systray.AddMenuItem("Statistiken...", "")
	systray.AddSeparator()
	mToggle := systray.AddMenuItem("Pausieren", "")
	mToggleItem = mToggle
	systray.AddSeparator()
	mZIP := systray.AddMenuItem("ZIP exportieren", "")
	systray.AddSeparator()
	mQuit := systray.AddMenuItem("Beenden", "")

	startHotkeyListener(hotkeyPauseCh)

	go func() {
		if err := recorder(cfg, pauseCh, stopCh, restartCh, func(count int, paused bool) {
			if paused {
				mStatus.SetTitle("Pausiert")
			} else {
				mStatus.SetTitle(fmt.Sprintf("%d Screenshots aufgenommen", count))
				cnt, size, _ := dbStats()
				systray.SetTooltip(fmt.Sprintf("Session Recorder - %d Screenshots | DB: %s", cnt, formatBytes(size)))
			}
		}); err != nil {
			mStatus.SetTitle("Fehler: " + err.Error())
		}
	}()

	go func() {
		for {
			select {
			case <-mSettings.ClickedCh:
				openMainWindow(viewSettings)
			case <-mLogs.ClickedCh:
				openMainWindow(viewLogs)
			case <-mGallery.ClickedCh:
				openMainWindow(viewGallery)
			case <-mStats.ClickedCh:
				openMainWindow(viewStats)
			case <-mToggle.ClickedCh:
				togglePause()
			case <-hotkeyPauseCh:
				togglePause()
			case <-mZIP.ClickedCh:
				exportZIPAll(cfg.OutputDir)
			case <-mQuit.ClickedCh:
				stopCh <- struct{}{}
				systray.Quit()
			}
		}
	}()
}

func onExit() {
	closeDB()
}

func formatBytes(b int64) string {
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case b >= gb:
		return fmt.Sprintf("%.1f GB", float64(b)/gb)
	case b >= mb:
		return fmt.Sprintf("%.1f MB", float64(b)/mb)
	case b >= kb:
		return fmt.Sprintf("%.0f KB", float64(b)/kb)
	default:
		return fmt.Sprintf("%d B", b)
	}
}
