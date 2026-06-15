package main

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"gioui.org/app"
	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type statsState struct {
	period     int // 0=today, 1=week, 2=all
	data       []ProcessStat
	loadErr    string
	todayBtn   widget.Clickable
	weekBtn    widget.Clickable
	allBtn     widget.Clickable
	refreshBtn widget.Clickable
	list       widget.List
}

func (s *statsState) load() {
	var since time.Time
	switch s.period {
	case 0:
		y, m, d := time.Now().Date()
		since = time.Date(y, m, d, 0, 0, 0, 0, time.Local)
	case 1:
		since = time.Now().AddDate(0, 0, -7)
	default:
		since = time.Time{} // epoch
	}
	data, err := dbProcessStats(since)
	if err != nil {
		s.loadErr = err.Error()
		return
	}
	s.data = data
	s.loadErr = ""
}

func openStats() {
	go func() {
		s := &statsState{period: 0}
		s.list.Axis = layout.Vertical
		s.load()

		w := new(app.Window)
		w.Option(
			app.Title("Session Recorder - Statistiken"),
			app.Size(unit.Dp(560), unit.Dp(520)),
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

				if s.todayBtn.Clicked(gtx) {
					s.period = 0
					s.load()
				}
				if s.weekBtn.Clicked(gtx) {
					s.period = 1
					s.load()
				}
				if s.allBtn.Clicked(gtx) {
					s.period = 2
					s.load()
				}
				if s.refreshBtn.Clicked(gtx) {
					s.load()
				}

				drawStats(gtx, th, s)
				e.Frame(&ops)
			}
		}
	}()
}

var barColors = []color.NRGBA{
	{R: 70, G: 130, B: 220, A: 255},
	{R: 70, G: 190, B: 130, A: 255},
	{R: 220, G: 130, B: 70, A: 255},
	{R: 180, G: 70, B: 220, A: 255},
	{R: 220, G: 200, B: 60, A: 255},
}

func drawStats(gtx layout.Context, th *material.Theme, s *statsState) {
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		// Period selector + refresh
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8),
				Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(periodBtn(th, &s.todayBtn, "Heute", s.period == 0)),
						layout.Rigid(layout.Spacer{Width: unit.Dp(4)}.Layout),
						layout.Rigid(periodBtn(th, &s.weekBtn, "Woche", s.period == 1)),
						layout.Rigid(layout.Spacer{Width: unit.Dp(4)}.Layout),
						layout.Rigid(periodBtn(th, &s.allBtn, "Gesamt", s.period == 2)),
						layout.Flexed(1, layout.Spacer{}.Layout),
						layout.Rigid(material.Button(th, &s.refreshBtn, "Aktualisieren").Layout),
					)
				})
		}),

		// Error or chart
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if s.loadErr != "" {
				lbl := material.Body1(th, "Fehler: "+s.loadErr)
				lbl.Color = color.NRGBA{R: 220, G: 80, B: 80, A: 255}
				return layout.Center.Layout(gtx, lbl.Layout)
			}
			if len(s.data) == 0 {
				return layout.Center.Layout(gtx,
					material.Body1(th, "Keine Daten im gewaehlten Zeitraum").Layout)
			}

			maxCount := s.data[0].Count

			return material.List(th, &s.list).Layout(gtx, len(s.data),
				func(gtx layout.Context, i int) layout.Dimensions {
					row := s.data[i]
					secs := row.Count * cfg.IntervalSeconds
					timeStr := formatDuration(secs)
					barColor := barColors[i%len(barColors)]

					return layout.Inset{
						Top: unit.Dp(4), Bottom: unit.Dp(4),
						Left: unit.Dp(12), Right: unit.Dp(12),
					}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										lbl := material.Body2(th, row.ProcessName)
										lbl.Color = color.NRGBA{R: 210, G: 210, B: 210, A: 255}
										return lbl.Layout(gtx)
									}),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										lbl := material.Body2(th, fmt.Sprintf("%d  %s", row.Count, timeStr))
										lbl.Color = color.NRGBA{R: 160, G: 160, B: 160, A: 255}
										return lbl.Layout(gtx)
									}),
								)
							}),
							layout.Rigid(layout.Spacer{Height: unit.Dp(3)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								totalW := gtx.Constraints.Max.X
								barH := gtx.Dp(12)
								frac := float64(row.Count) / float64(maxCount)
								barW := int(frac * float64(totalW))
								if barW < 2 {
									barW = 2
								}
								paint.FillShape(gtx.Ops, barColor,
									clip.Rect{Max: image.Pt(barW, barH)}.Op())
								return layout.Dimensions{Size: image.Pt(totalW, barH)}
							}),
						)
					})
				})
		}),
	)
}

func periodBtn(th *material.Theme, btn *widget.Clickable, label string, active bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		b := material.Button(th, btn, label)
		if !active {
			b.Background = color.NRGBA{R: 50, G: 50, B: 50, A: 255}
		}
		return b.Layout(gtx)
	}
}

func formatDuration(secs int) string {
	if secs < 60 {
		return fmt.Sprintf("%ds", secs)
	}
	if secs < 3600 {
		return fmt.Sprintf("%dm", secs/60)
	}
	return fmt.Sprintf("%dh%02dm", secs/3600, (secs%3600)/60)
}
