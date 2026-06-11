package main

import (
	"fmt"
	"image/color"

	"github.com/lxn/walk"
)

func setupTray(mw *walk.MainWindow) error {
	iconRec, err := walk.NewIconFromImageForDPI(makeIconImage(color.RGBA{R: 220, G: 50, B: 50, A: 255}), 96)
	if err != nil {
		// Fallback auf generisches Icon
		iconRec, err = walk.Resources.Icon("3")
		if err != nil {
			return fmt.Errorf("icon laden: %w", err)
		}
	}
	iconPau, err := walk.NewIconFromImageForDPI(makeIconImage(color.RGBA{R: 230, G: 180, B: 0, A: 255}), 96)
	if err != nil {
		iconPau = iconRec
	}

	ni, err := walk.NewNotifyIcon(mw)
	if err != nil {
		return fmt.Errorf("notify icon: %w", err)
	}
	ni.SetIcon(iconRec)
	ni.SetToolTip("Session Recorder")
	ni.SetVisible(true)

	// Einstellungen per Doppelklick
	ni.MouseDown().Attach(func(x, y int, button walk.MouseButton) {
		if button == walk.LeftButton {
			openSettings(mw)
		}
	})

	cm := ni.ContextMenu()

	statusAction := walk.NewAction()
	statusAction.SetText("Startet...")
	statusAction.SetEnabled(false)
	cm.Actions().Add(statusAction)

	cm.Actions().Add(walk.NewSeparatorAction())

	settingsAction := walk.NewAction()
	settingsAction.SetText("Einstellungen...")
	settingsAction.Triggered().Attach(func() { openSettings(mw) })
	cm.Actions().Add(settingsAction)

	cm.Actions().Add(walk.NewSeparatorAction())

	toggleAction := walk.NewAction()
	toggleAction.SetText("Pausieren")
	paused := false
	toggleAction.Triggered().Attach(func() {
		paused = !paused
		pauseCh <- struct{}{}
		if paused {
			toggleAction.SetText("Fortsetzen")
			ni.SetIcon(iconPau)
			ni.SetToolTip("Session Recorder - Pausiert")
		} else {
			toggleAction.SetText("Pausieren")
			ni.SetIcon(iconRec)
		}
	})
	cm.Actions().Add(toggleAction)

	cm.Actions().Add(walk.NewSeparatorAction())

	quitAction := walk.NewAction()
	quitAction.SetText("Beenden")
	quitAction.Triggered().Attach(func() {
		stopCh <- struct{}{}
		ni.Dispose()
		mw.Close()
	})
	cm.Actions().Add(quitAction)

	// Recorder starten
	go func() {
		if err := recorder(cfg, pauseCh, stopCh, restartCh, func(count int, p bool) {
			mw.Synchronize(func() {
				if p {
					statusAction.SetText("Pausiert")
				} else {
					statusAction.SetText(fmt.Sprintf("%d Screenshots aufgenommen", count))
					ni.SetToolTip(fmt.Sprintf("Session Recorder - %d Screenshots", count))
				}
			})
		}); err != nil {
			mw.Synchronize(func() {
				statusAction.SetText("Fehler: " + err.Error())
			})
		}
	}()

	return nil
}
