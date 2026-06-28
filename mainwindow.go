package main

import (
	"image"
	"image/color"
	"sync"

	"gioui.org/app"
	"gioui.org/font/gofont"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type viewID int

const (
	viewGallery viewID = iota
	viewStats
	viewSettings
	viewLogs
	viewVacuum
)

type mainWindowState struct {
	activeView viewID

	navGallery  widget.Clickable
	navStats    widget.Clickable
	navSettings widget.Clickable
	navLogs     widget.Clickable
	navVacuum   widget.Clickable
	pauseBtn    widget.Clickable

	gallery  *galleryState
	stats    *statsState
	settings *settingsState
	vacuum   *vacuumState

	logList     widget.List
	logClearBtn widget.Clickable
}

var (
	mainWin      *app.Window
	mainWinMu    sync.Mutex
	mainViewSwCh = make(chan viewID, 1)
)

func openMainWindow(view viewID) {
	mainWinMu.Lock()
	w := mainWin
	mainWinMu.Unlock()

	if w != nil {
		select {
		case mainViewSwCh <- view:
		default:
		}
		w.Perform(system.ActionRaise)
		return
	}

	go func() {
		s := &mainWindowState{activeView: view}
		s.gallery = newGalleryState()
		s.gallery.loadCurrent()
		s.stats = &statsState{period: 0}
		s.stats.list.Axis = layout.Vertical
		s.stats.load()
		s.settings = newSettingsState()
		s.vacuum = newVacuumState()
		s.logList.Axis = layout.Vertical

		w := new(app.Window)
		w.Option(
			app.Title("Session Recorder"),
			app.Size(unit.Dp(1200), unit.Dp(760)),
		)

		mainWinMu.Lock()
		mainWin = w
		mainWinMu.Unlock()

		th := material.NewTheme()
		th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))

		var ops op.Ops
		for {
			switch e := w.Event().(type) {
			case app.DestroyEvent:
				mainWinMu.Lock()
				mainWin = nil
				mainWinMu.Unlock()
				return
			case app.FrameEvent:
				select {
				case v := <-mainViewSwCh:
					s.activeView = v
				default:
				}
				gtx := app.NewContext(&ops, e)
				drawMainWindow(gtx, th, s)
				e.Frame(&ops)
			}
		}
	}()
}

func drawMainWindow(gtx layout.Context, th *material.Theme, s *mainWindowState) {
	if s.navGallery.Clicked(gtx) {
		s.activeView = viewGallery
	}
	if s.navStats.Clicked(gtx) {
		s.activeView = viewStats
	}
	if s.navSettings.Clicked(gtx) {
		s.activeView = viewSettings
		s.settings = newSettingsState()
	}
	if s.navLogs.Clicked(gtx) {
		s.activeView = viewLogs
	}
	if s.navVacuum.Clicked(gtx) {
		s.activeView = viewVacuum
		s.vacuum.loadTotals()
	}
	if s.pauseBtn.Clicked(gtx) {
		togglePause()
	}

	layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			sideW := gtx.Dp(160)
			gtx.Constraints = layout.Exact(image.Pt(sideW, gtx.Constraints.Max.Y))
			return drawSidebar(gtx, th, s)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			sz := image.Pt(gtx.Dp(1), gtx.Constraints.Max.Y)
			paint.FillShape(gtx.Ops, color.NRGBA{R: 45, G: 45, B: 45, A: 255},
				clip.Rect{Max: sz}.Op())
			return layout.Dimensions{Size: sz}
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			switch s.activeView {
			case viewGallery:
				return drawGallery(gtx, th, s.gallery)
			case viewStats:
				return drawStats(gtx, th, s.stats)
			case viewSettings:
				return drawSettingsForm(gtx, th, s.settings, func() {
					s.activeView = viewGallery
				})
			case viewLogs:
				return drawLogPanel(gtx, th, s)
			case viewVacuum:
				return drawVacuumPanel(gtx, th, s.vacuum)
			}
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}),
	)
}

func drawSidebar(gtx layout.Context, th *material.Theme, s *mainWindowState) layout.Dimensions {
	paint.FillShape(gtx.Ops,
		color.NRGBA{R: 28, G: 28, B: 30, A: 255},
		clip.Rect{Max: gtx.Constraints.Max}.Op())

	type navItem struct {
		label  string
		view   viewID
		btn    *widget.Clickable
		active bool
	}
	items := []navItem{
		{"Galerie", viewGallery, &s.navGallery, s.activeView == viewGallery},
		{"Statistiken", viewStats, &s.navStats, s.activeView == viewStats},
		{"Einstellungen", viewSettings, &s.navSettings, s.activeView == viewSettings},
		{"Aufraeumen", viewVacuum, &s.navVacuum, s.activeView == viewVacuum},
		{"Logs", viewLogs, &s.navLogs, s.activeView == viewLogs},
	}

	children := make([]layout.FlexChild, 0, len(items)+2)

	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{
			Top: unit.Dp(14), Bottom: unit.Dp(14),
			Left: unit.Dp(14), Right: unit.Dp(8),
		}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			lbl := material.Body2(th, "Screen DVR")
			lbl.Color = color.NRGBA{R: 100, G: 160, B: 255, A: 255}
			return lbl.Layout(gtx)
		})
	}))

	for _, item := range items {
		item := item
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return material.Clickable(gtx, item.btn, func(gtx layout.Context) layout.Dimensions {
				h := gtx.Dp(44)
				w := gtx.Constraints.Max.X
				sz := image.Pt(w, h)
				gtx.Constraints = layout.Exact(sz)

				if item.active {
					paint.FillShape(gtx.Ops,
						color.NRGBA{R: 44, G: 44, B: 56, A: 255},
						clip.Rect{Max: sz}.Op())
					paint.FillShape(gtx.Ops,
						color.NRGBA{R: 100, G: 160, B: 255, A: 255},
						clip.Rect{Max: image.Pt(gtx.Dp(3), h)}.Op())
				}

				return layout.Inset{Left: unit.Dp(18), Right: unit.Dp(8)}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions {
						lbl := material.Body1(th, item.label)
						if item.active {
							lbl.Color = color.NRGBA{R: 230, G: 230, B: 240, A: 255}
						} else {
							lbl.Color = color.NRGBA{R: 140, G: 140, B: 155, A: 255}
						}
						return layout.W.Layout(gtx, lbl.Layout)
					})
			})
		}))
	}

	children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}))

	// Recording status + start/stop control, pinned to the bottom.
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return drawRecordControl(gtx, th, s)
	}))

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func drawRecordControl(gtx layout.Context, th *material.Theme, s *mainWindowState) layout.Dimensions {
	paused := isPaused()

	return layout.Inset{
		Top: unit.Dp(8), Bottom: unit.Dp(12),
		Left: unit.Dp(14), Right: unit.Dp(14),
	}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			// Status line with colored dot.
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						d := gtx.Dp(9)
						dot := color.NRGBA{R: 80, G: 200, B: 100, A: 255}
						if paused {
							dot = color.NRGBA{R: 210, G: 170, B: 60, A: 255}
						}
						sz := image.Pt(d, d)
						paint.FillShape(gtx.Ops, dot, clip.Ellipse{Max: sz}.Op(gtx.Ops))
						return layout.Dimensions{Size: sz}
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						txt := "Aufnahme aktiv"
						if paused {
							txt = "Pausiert"
						}
						lbl := material.Body2(th, txt)
						lbl.Color = color.NRGBA{R: 180, G: 180, B: 190, A: 255}
						return lbl.Layout(gtx)
					}),
				)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
			// Toggle button.
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				label := "Pausieren"
				bg := color.NRGBA{R: 150, G: 60, B: 60, A: 255}
				if paused {
					label = "Fortsetzen"
					bg = color.NRGBA{R: 50, G: 120, B: 70, A: 255}
				}
				b := material.Button(th, &s.pauseBtn, label)
				b.Background = bg
				return b.Layout(gtx)
			}),
		)
	})
}
