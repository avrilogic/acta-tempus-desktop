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
	systray.AddSeparator()
	mToggle := systray.AddMenuItem("Pausieren", "")
	systray.AddSeparator()
	mQuit := systray.AddMenuItem("Beenden", "")

	go func() {
		if err := recorder(cfg, pauseCh, stopCh, restartCh, func(count int, paused bool) {
			if paused {
				mStatus.SetTitle("Pausiert")
			} else {
				mStatus.SetTitle(fmt.Sprintf("%d Screenshots aufgenommen", count))
				systray.SetTooltip(fmt.Sprintf("Session Recorder - %d Screenshots", count))
			}
		}); err != nil {
			mStatus.SetTitle("Fehler: " + err.Error())
		}
	}()

	go func() {
		paused := false
		for {
			select {
			case <-mSettings.ClickedCh:
				openSettings()
			case <-mLogs.ClickedCh:
				openLogViewer()
			case <-mGallery.ClickedCh:
				openGallery()
			case <-mToggle.ClickedCh:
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
