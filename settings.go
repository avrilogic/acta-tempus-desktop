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
	interval        widget.Editor
	quality         widget.Editor
	threshold       widget.Editor
	outputDir       widget.Editor
	scaleFactor     widget.Editor
	idleTimeout     widget.Editor
	retentionDays   widget.Editor
	stitch          widget.Bool
	scheduleEnabled widget.Bool
	scheduleFrom    widget.Editor
	scheduleTo      widget.Editor
	scheduleDays    widget.Editor
	save            widget.Clickable
	cancel          widget.Clickable
	errMsg          string
}

func openSettings() {
	go func() {
		s := &settingsState{}

		initEditor := func(ed *widget.Editor, val string, filter string) {
			ed.SingleLine = true
			ed.Filter = filter
			ed.SetText(val)
		}

		initEditor(&s.interval, fmt.Sprintf("%d", cfg.IntervalSeconds), "0123456789")
		initEditor(&s.quality, fmt.Sprintf("%d", cfg.JpegQuality), "0123456789")
		initEditor(&s.threshold, fmt.Sprintf("%.1f", cfg.ChangeThreshold), "0123456789.")
		initEditor(&s.outputDir, cfg.OutputDir, "")
		initEditor(&s.scaleFactor, fmt.Sprintf("%.2f", cfg.ScaleFactor), "0123456789.")
		initEditor(&s.idleTimeout, fmt.Sprintf("%d", cfg.IdleTimeoutMinutes), "0123456789")
		initEditor(&s.retentionDays, fmt.Sprintf("%d", cfg.RetentionDays), "0123456789")
		initEditor(&s.scheduleFrom, cfg.ScheduleFrom, "0123456789:")
		initEditor(&s.scheduleTo, cfg.ScheduleTo, "0123456789:")
		days := make([]string, len(cfg.ScheduleDays))
		for i, d := range cfg.ScheduleDays {
			days[i] = fmt.Sprintf("%d", d)
		}
		initEditor(&s.scheduleDays, strings.Join(days, ","), "0123456789,")

		s.stitch.Value = cfg.StitchMonitors
		s.scheduleEnabled.Value = cfg.ScheduleEnabled

		w := new(app.Window)
		w.Option(
			app.Title("Session Recorder - Einstellungen"),
			app.Size(unit.Dp(420), unit.Dp(760)),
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
				drawSettingsForm(gtx, th, s, w)
				e.Frame(&ops)
			}
		}
	}()
}

func drawSettingsForm(gtx layout.Context, th *material.Theme, s *settingsState, w *app.Window) {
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
			layout.Rigid(field(th, "Skalierungsfaktor (0.1 - 1.0)", &s.scaleFactor)),
			layout.Rigid(gap(10)),
			layout.Rigid(field(th, "Idle-Timeout Minuten (0 = aus)", &s.idleTimeout)),
			layout.Rigid(gap(10)),
			layout.Rigid(field(th, "Bilder aufbewahren Tage (0 = immer)", &s.retentionDays)),
			layout.Rigid(gap(14)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return material.CheckBox(th, &s.stitch, "Monitore zusammenfuehren").Layout(gtx)
			}),
			layout.Rigid(gap(14)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return material.CheckBox(th, &s.scheduleEnabled, "Zeitplan aktiv").Layout(gtx)
			}),
			layout.Rigid(gap(8)),
			layout.Rigid(field(th, "Zeitplan von (HH:MM)", &s.scheduleFrom)),
			layout.Rigid(gap(10)),
			layout.Rigid(field(th, "Zeitplan bis (HH:MM)", &s.scheduleTo)),
			layout.Rigid(gap(10)),
			layout.Rigid(field(th, "Wochentage (0=So..6=Sa, z.B. 1,2,3,4,5)", &s.scheduleDays)),
			layout.Rigid(gap(8)),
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
	scale, err := strconv.ParseFloat(strings.TrimSpace(s.scaleFactor.Text()), 64)
	if err != nil || scale <= 0 || scale > 1.0 {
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
	from := strings.TrimSpace(s.scheduleFrom.Text())
	to := strings.TrimSpace(s.scheduleTo.Text())
	if !validHHMM(from) {
		return fmt.Errorf("Zeitplan-Von muss Format HH:MM haben (z.B. 08:00)")
	}
	if !validHHMM(to) {
		return fmt.Errorf("Zeitplan-Bis muss Format HH:MM haben (z.B. 18:00)")
	}
	var scheduleDays []int
	for _, part := range strings.Split(strings.TrimSpace(s.scheduleDays.Text()), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		d, err := strconv.Atoi(part)
		if err != nil || d < 0 || d > 6 {
			return fmt.Errorf("Wochentag muss 0-6 sein (0=So): %q", part)
		}
		scheduleDays = append(scheduleDays, d)
	}

	cfg.IntervalSeconds = interval
	cfg.JpegQuality = quality
	cfg.ChangeThreshold = threshold
	cfg.OutputDir = outDir
	cfg.ScaleFactor = scale
	cfg.StitchMonitors = s.stitch.Value
	cfg.IdleTimeoutMinutes = idleTimeout
	cfg.RetentionDays = retDays
	cfg.ScheduleEnabled = s.scheduleEnabled.Value
	cfg.ScheduleFrom = from
	cfg.ScheduleTo = to
	cfg.ScheduleDays = scheduleDays

	if err := SaveConfig("config.yaml", cfg); err != nil {
		return fmt.Errorf("Konnte nicht speichern: %w", err)
	}
	restartCh <- cfg

	if retDays > 0 {
		go func() {
			if _, err := dbCleanup(retDays); err != nil {
				logAdd("Cleanup-Fehler: %v", err)
			}
		}()
	}
	return nil
}

func validHHMM(s string) bool {
	var h, m int
	n, _ := fmt.Sscanf(s, "%d:%d", &h, &m)
	return n == 2 && h >= 0 && h <= 23 && m >= 0 && m <= 59
}
