package main

import (
	"fmt"

	"fyne.io/systray"
)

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
		paused := false

		togglePause := func() {
			paused = !paused
			pauseCh <- struct{}{}
			if paused {
				mToggle.SetTitle("Fortsetzen")
				systray.SetIcon(iconPausedPNG)
				systray.SetTooltip("Session Recorder - Pausiert")
			} else {
				mToggle.SetTitle("Pausieren")
				systray.SetIcon(iconRecordingPNG)
			}
		}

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
