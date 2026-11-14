// Package tray runs the notification-area icon and its menu.
package tray

import (
	"fmt"

	"fyne.io/systray"

	"screen-dvr/assets"
	"screen-dvr/internal/capture"
	"screen-dvr/internal/db"
	"screen-dvr/internal/export"
	"screen-dvr/internal/state"
	"screen-dvr/internal/ui"
	"screen-dvr/internal/version"
	"screen-dvr/internal/winapi"
)

var mToggleItem *systray.MenuItem

// ShowPaused updates the menu entry, icon and tooltip after a pause toggle.
// Register it with state.OnPauseChange.
func ShowPaused(paused bool) {
	if paused {
		if mToggleItem != nil {
			mToggleItem.SetTitle("Fortsetzen")
		}
		systray.SetIcon(assets.TrayPaused)
		systray.SetTooltip(version.Name + " - Pausiert")
	} else {
		if mToggleItem != nil {
			mToggleItem.SetTitle("Pausieren")
		}
		systray.SetIcon(assets.TrayRecording)
	}
}

// OnReady sets up the tray and starts the recorder. Pass it to systray.Run.
func OnReady() {
	systray.SetIcon(assets.TrayRecording)
	systray.SetTitle(version.Name)
	systray.SetTooltip(version.Name)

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

	winapi.StartHotkeyListener(state.HotkeyPauseCh)

	go func() {
		err := capture.Run(state.Config(), state.PauseCh, state.StopCh, state.RestartCh, func(count int, paused bool) {
			if paused {
				mStatus.SetTitle("Pausiert")
			} else {
				mStatus.SetTitle(fmt.Sprintf("%d Screenshots aufgenommen", count))
				cnt, size, _ := db.Stats()
				systray.SetTooltip(fmt.Sprintf("%s - %d Screenshots | DB: %s", version.Name, cnt, ui.FormatBytes(size)))
			}
		})
		if err != nil {
			mStatus.SetTitle("Fehler: " + err.Error())
		}
	}()

	go func() {
		for {
			select {
			case <-mSettings.ClickedCh:
				ui.OpenMainWindow(ui.ViewSettings)
			case <-mLogs.ClickedCh:
				ui.OpenMainWindow(ui.ViewLogs)
			case <-mGallery.ClickedCh:
				ui.OpenMainWindow(ui.ViewGallery)
			case <-mStats.ClickedCh:
				ui.OpenMainWindow(ui.ViewStats)
			case <-mToggle.ClickedCh:
				state.TogglePause()
			case <-state.HotkeyPauseCh:
				state.TogglePause()
			case <-mZIP.ClickedCh:
				export.ZIPAll(state.Config().OutputDir)
			case <-mQuit.ClickedCh:
				state.StopCh <- struct{}{}
				systray.Quit()
			}
		}
	}()
}

// OnExit closes the database. Pass it to systray.Run.
func OnExit() {
	db.Close()
}
