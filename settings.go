package main

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"gioui.org/app"
	"gioui.org/font/gofont"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type settingsState struct {
	interval      widget.Editor
	quality       widget.Editor
	threshold     widget.Editor
	outputDir     widget.Editor
	maxWidth      widget.Editor
	idleTimeout   widget.Editor
	retentionDays widget.Editor
	stitch        widget.Bool
	save          widget.Clickable
	cancel        widget.Clickable
	errMsg        string
}

func openSettings() {
	go func() {
		s := &settingsState{}
		s.interval.SingleLine = true
		s.interval.Filter = "0123456789"
		s.interval.SetText(fmt.Sprintf("%d", cfg.IntervalSeconds))

		s.quality.SingleLine = true
		s.quality.Filter = "0123456789"
		s.quality.SetText(fmt.Sprintf("%d", cfg.JpegQuality))

		s.threshold.SingleLine = true
		s.threshold.Filter = "0123456789."
		s.threshold.SetText(fmt.Sprintf("%.1f", cfg.ChangeThreshold))

		s.outputDir.SingleLine = true
		s.outputDir.SetText(cfg.OutputDir)

		s.maxWidth.SingleLine = true
		s.maxWidth.Filter = "0123456789."
		s.maxWidth.SetText(fmt.Sprintf("%.2f", cfg.ScaleFactor))

		s.idleTimeout.SingleLine = true
		s.idleTimeout.Filter = "0123456789"
		s.idleTimeout.SetText(fmt.Sprintf("%d", cfg.IdleTimeoutMinutes))

		s.retentionDays.SingleLine = true
		s.retentionDays.Filter = "0123456789"
		s.retentionDays.SetText(fmt.Sprintf("%d", cfg.RetentionDays))

		s.stitch.Value = cfg.StitchMonitors

		w := new(app.Window)
		w.Option(
			app.Title("Session Recorder - Einstellungen"),
			app.Size(unit.Dp(420), unit.Dp(560)),
		)

		th := material.NewTheme()
		th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))

		var ops op.Ops
		for {
			switch e := w.Event().(type) {
			case app.DestroyEvent:
				return
			case app.FrameEvent:
				gtx := app.NewContext(&ops, e)
				drawForm(gtx, th, s, w)
				e.Frame(&ops)
			}
		}
	}()
}

func drawForm(gtx layout.Context, th *material.Theme, s *settingsState, w *app.Window) {
	layout.UniformInset(unit.Dp(20)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(field(th, "Intervall (Sekunden)", &s.interval)),
			layout.Rigid(gap(10)),
			layout.Rigid(field(th, "JPEG-Qualitaet (1-100)", &s.quality)),
			layout.Rigid(gap(10)),
			layout.Rigid(field(th, "Aenderungsschwelle (0 = aus)", &s.threshold)),
			layout.Rigid(gap(10)),
			layout.Rigid(field(th, "Ausgabe-Verzeichnis", &s.outputDir)),
			layout.Rigid(gap(10)),
			layout.Rigid(field(th, "Skalierungsfaktor (0.1 - 1.0)", &s.maxWidth)),
			layout.Rigid(gap(10)),
			layout.Rigid(field(th, "Idle-Timeout Minuten (0 = aus)", &s.idleTimeout)),
			layout.Rigid(gap(10)),
			layout.Rigid(field(th, "Bilder aufbewahren Tage (0 = immer)", &s.retentionDays)),
			layout.Rigid(gap(14)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return material.CheckBox(th, &s.stitch, "Monitore zusammenfuehren").Layout(gtx)
			}),
			layout.Rigid(gap(6)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if s.errMsg == "" {
					return layout.Dimensions{}
				}
				lbl := material.Body2(th, s.errMsg)
				lbl.Color = color.NRGBA{R: 200, A: 255}
				return lbl.Layout(gtx)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: gtx.Constraints.Min}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{}.Layout(gtx,
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if s.cancel.Clicked(gtx) {
							w.Perform(system.ActionClose)
						}
						return material.Button(th, &s.cancel, "Abbrechen").Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if s.save.Clicked(gtx) {
							if err := applySettings(s); err != nil {
								s.errMsg = err.Error()
							} else {
								w.Perform(system.ActionClose)
							}
						}
						return material.Button(th, &s.save, "Speichern").Layout(gtx)
					}),
				)
			}),
		)
	})
}

func field(th *material.Theme, label string, ed *widget.Editor) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(material.Body2(th, label).Layout),
			layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
			layout.Rigid(material.Editor(th, ed, "").Layout),
		)
	}
}

func gap(dp float32) layout.Widget {
	return layout.Spacer{Height: unit.Dp(dp)}.Layout
}

func applySettings(s *settingsState) error {
	interval, err := strconv.Atoi(strings.TrimSpace(s.interval.Text()))
	if err != nil || interval < 1 {
		return fmt.Errorf("Intervall muss eine ganze Zahl >= 1 sein")
	}
	quality, err := strconv.Atoi(strings.TrimSpace(s.quality.Text()))
	if err != nil || quality < 1 || quality > 100 {
		return fmt.Errorf("Qualitaet muss zwischen 1 und 100 liegen")
	}
	threshold, err := strconv.ParseFloat(strings.TrimSpace(s.threshold.Text()), 64)
	if err != nil || threshold < 0 {
		return fmt.Errorf("Schwellwert muss >= 0 sein")
	}
	outDir := strings.TrimSpace(s.outputDir.Text())
	if outDir == "" {
		return fmt.Errorf("Ausgabe-Verzeichnis darf nicht leer sein")
	}
	scaleFactor, err := strconv.ParseFloat(strings.TrimSpace(s.maxWidth.Text()), 64)
	if err != nil || scaleFactor <= 0 || scaleFactor > 1.0 {
		return fmt.Errorf("Skalierungsfaktor muss zwischen 0.1 und 1.0 liegen")
	}
	idleTimeout, err := strconv.Atoi(strings.TrimSpace(s.idleTimeout.Text()))
	if err != nil || idleTimeout < 0 {
		return fmt.Errorf("Idle-Timeout muss >= 0 sein")
	}
	retDays, err := strconv.Atoi(strings.TrimSpace(s.retentionDays.Text()))
	if err != nil || retDays < 0 {
		return fmt.Errorf("Aufbewahrungs-Tage muessen >= 0 sein")
	}

	cfg.IntervalSeconds = interval
	cfg.JpegQuality = quality
	cfg.ChangeThreshold = threshold
	cfg.OutputDir = outDir
	cfg.ScaleFactor = scaleFactor
	cfg.StitchMonitors = s.stitch.Value
	cfg.IdleTimeoutMinutes = idleTimeout
	cfg.RetentionDays = retDays

	if err := SaveConfig("config.yaml", cfg); err != nil {
		return fmt.Errorf("Konnte nicht speichern: %w", err)
	}
	restartCh <- cfg

	// Run retention cleanup immediately if enabled.
	if retDays > 0 {
		go func() {
			if _, err := dbCleanup(retDays); err != nil {
				logAdd("Cleanup-Fehler: %v", err)
			}
		}()
	}

	return nil
}
