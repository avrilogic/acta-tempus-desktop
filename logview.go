package main

import (
	"fmt"
	"image/color"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

const maxLogEntries = 1000

type logEntry struct {
	t   time.Time
	msg string
}

var (
	logMu      sync.Mutex
	logEntries []logEntry
)

func logAdd(format string, args ...any) {
	logMu.Lock()
	defer logMu.Unlock()
	logEntries = append(logEntries, logEntry{t: time.Now(), msg: fmt.Sprintf(format, args...)})
	if len(logEntries) > maxLogEntries {
		logEntries = logEntries[len(logEntries)-maxLogEntries:]
	}
}

func openLogViewer() {
	go func() {
		w := new(app.Window)
		w.Option(
			app.Title("Session Recorder - Logs"),
			app.Size(unit.Dp(680), unit.Dp(460)),
		)
		th := material.NewTheme()
		th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))

		var (
			ops      op.Ops
			list     widget.List
			clearBtn widget.Clickable
		)
		list.Axis = layout.Vertical

		for {
			switch e := w.Event().(type) {
			case app.DestroyEvent:
				return
			case app.FrameEvent:
				gtx := app.NewContext(&ops, e)

				if clearBtn.Clicked(gtx) {
					logMu.Lock()
					logEntries = logEntries[:0]
					logMu.Unlock()
				}

				logMu.Lock()
				entries := make([]logEntry, len(logEntries))
				copy(entries, logEntries)
				logMu.Unlock()

				layout.Flex{Axis: layout.Vertical}.Layout(gtx,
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
								layout.Rigid(material.Button(th, &clearBtn, "Leeren").Layout),
							)
						})
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return material.List(th, &list).Layout(gtx, len(entries), func(gtx layout.Context, i int) layout.Dimensions {
							// Neueste zuerst
							entry := entries[len(entries)-1-i]
							ts := entry.t.Format("15:04:05.000")
							lbl := material.Body2(th, fmt.Sprintf("[%s]  %s", ts, entry.msg))
							lbl.Color = color.NRGBA{R: 210, G: 210, B: 210, A: 255}
							return layout.Inset{
								Top: unit.Dp(2), Bottom: unit.Dp(2),
								Left: unit.Dp(10), Right: unit.Dp(8),
							}.Layout(gtx, lbl.Layout)
						})
					}),
				)

				// Alle 500ms neu zeichnen um neue Eintraege zu zeigen
				gtx.Execute(op.InvalidateCmd{At: time.Now().Add(500 * time.Millisecond)})
				e.Frame(&ops)
			}
		}
	}()
}
