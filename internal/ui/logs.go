package ui

import (
	"fmt"
	"image/color"
	"time"

	"screen-dvr/internal/eventlog"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

func drawLogPanel(gtx layout.Context, th *material.Theme, s *mainWindowState) layout.Dimensions {
	if s.logClearBtn.Clicked(gtx) {
		eventlog.Clear()
	}

	entries := eventlog.Entries()

	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{
				Top: unit.Dp(6), Bottom: unit.Dp(6),
				Left: unit.Dp(10), Right: unit.Dp(10),
			}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						lbl := material.Body2(th, fmt.Sprintf("%d Eintraege", len(entries)))
						lbl.Color = color.NRGBA{R: 160, G: 160, B: 160, A: 255}
						return lbl.Layout(gtx)
					}),
					layout.Rigid(material.Button(th, &s.logClearBtn, "Leeren").Layout),
				)
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return material.List(th, &s.logList).Layout(gtx, len(entries), func(gtx layout.Context, i int) layout.Dimensions {
				entry := entries[len(entries)-1-i]
				ts := entry.Time.Format("15:04:05.000")
				lbl := material.Body2(th, fmt.Sprintf("[%s]  %s", ts, entry.Msg))
				lbl.Color = color.NRGBA{R: 210, G: 210, B: 210, A: 255}
				return layout.Inset{
					Top: unit.Dp(2), Bottom: unit.Dp(2),
					Left: unit.Dp(10), Right: unit.Dp(8),
				}.Layout(gtx, lbl.Layout)
			})
		}),
	)

	gtx.Execute(op.InvalidateCmd{At: time.Now().Add(500 * time.Millisecond)})
	return dims
}
