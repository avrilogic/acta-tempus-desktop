package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"time"

	"gioui.org/app"
	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type galleryState struct {
	entries     []DBScreenshot
	idx         int
	playing     bool
	playSpeed   time.Duration
	nextAdvance time.Time

	loaded  int64
	imgSrc  paint.ImageOp
	loadErr string

	prev    widget.Clickable
	next    widget.Clickable
	play    widget.Clickable
	faster  widget.Clickable
	slower  widget.Clickable
	refresh widget.Clickable
}

func newGalleryState() *galleryState {
	g := &galleryState{playSpeed: 500 * time.Millisecond}
	if recDB != nil {
		if entries, err := dbList(); err == nil {
			g.entries = entries
		}
	}
	if len(g.entries) > 0 {
		g.idx = len(g.entries) - 1
	}
	return g
}

func (g *galleryState) loadCurrent() {
	if len(g.entries) == 0 || g.idx < 0 || g.idx >= len(g.entries) {
		g.loaded = 0
		g.loadErr = ""
		return
	}
	entry := g.entries[g.idx]
	if entry.ID == g.loaded {
		return
	}
	data, err := dbLoadJPEG(entry.ID)
	if err != nil {
		g.loadErr = err.Error()
		g.loaded = entry.ID
		return
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		g.loadErr = err.Error()
		g.loaded = entry.ID
		return
	}
	g.imgSrc = paint.NewImageOp(img)
	g.loaded = entry.ID
	g.loadErr = ""
}

func openGallery() {
	go func() {
		g := newGalleryState()
		g.loadCurrent()

		w := new(app.Window)
		w.Option(
			app.Title("Session Recorder - Galerie"),
			app.Size(unit.Dp(1000), unit.Dp(680)),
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

				n := len(g.entries)

				if g.prev.Clicked(gtx) && n > 0 {
					g.idx = (g.idx - 1 + n) % n
					g.loadCurrent()
				}
				if g.next.Clicked(gtx) && n > 0 {
					g.idx = (g.idx + 1) % n
					g.loadCurrent()
				}
				if g.play.Clicked(gtx) {
					g.playing = !g.playing
					if g.playing {
						g.nextAdvance = time.Now().Add(g.playSpeed)
					}
				}
				if g.faster.Clicked(gtx) && g.playSpeed > 100*time.Millisecond {
					g.playSpeed = g.playSpeed * 2 / 3
				}
				if g.slower.Clicked(gtx) {
					g.playSpeed = min(g.playSpeed*3/2, 5*time.Second)
				}
				if g.refresh.Clicked(gtx) {
					if entries, err := dbList(); err == nil {
						g.entries = entries
						n = len(g.entries)
						if n > 0 && g.idx >= n {
							g.idx = n - 1
						}
						g.loadCurrent()
					}
				}

				if g.playing && n > 0 && time.Now().After(g.nextAdvance) {
					g.idx = (g.idx + 1) % n
					g.loadCurrent()
					g.nextAdvance = time.Now().Add(g.playSpeed)
				}

				drawGallery(gtx, th, g)

				if g.playing {
					gtx.Execute(op.InvalidateCmd{At: g.nextAdvance})
				}

				e.Frame(&ops)
			}
		}
	}()
}

func drawGallery(gtx layout.Context, th *material.Theme, g *galleryState) {
	total := len(g.entries)

	var infoLine1, infoLine2 string
	if total == 0 {
		infoLine1 = "Keine Screenshots in der Datenbank - Aktualisieren druecken"
	} else if g.idx >= 0 && g.idx < total {
		e := g.entries[g.idx]
		ts := e.CapturedAt.Local().Format("2006-01-02  15:04:05")
		infoLine1 = fmt.Sprintf("[%d / %d]   %s   Sitzung: %s", g.idx+1, total, ts, e.SessionName)
		win := e.WindowTitle
		if len(win) > 90 {
			win = win[:90] + "..."
		}
		infoLine2 = fmt.Sprintf("%s  -  %s", e.ProcessName, win)
	}

	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		// Metadaten-Zeilen oben
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{
				Top: unit.Dp(6), Bottom: unit.Dp(4),
				Left: unit.Dp(12), Right: unit.Dp(12),
			}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						lbl := material.Body2(th, infoLine1)
						lbl.Color = color.NRGBA{R: 160, G: 160, B: 160, A: 255}
						return lbl.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if infoLine2 == "" {
							return layout.Dimensions{}
						}
						lbl := material.Body2(th, infoLine2)
						lbl.Color = color.NRGBA{R: 100, G: 190, B: 255, A: 255}
						return lbl.Layout(gtx)
					}),
				)
			})
		}),

		// Bildbereich
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if total == 0 {
				return layout.Center.Layout(gtx,
					material.Body1(th, "Keine Screenshots in der Datenbank").Layout)
			}
			if g.loadErr != "" {
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					lbl := material.Body1(th, "Ladefehler: "+g.loadErr)
					lbl.Color = color.NRGBA{R: 220, G: 80, B: 80, A: 255}
					return lbl.Layout(gtx)
				})
			}
			return widget.Image{
				Src:      g.imgSrc,
				Fit:      widget.Contain,
				Position: layout.Center,
			}.Layout(gtx)
		}),

		// Steuerleiste unten
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{
				Top: unit.Dp(8), Bottom: unit.Dp(10),
				Left: unit.Dp(12), Right: unit.Dp(12),
			}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(material.Button(th, &g.prev, "  <  ").Layout),
					layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						label := "  Play  "
						if g.playing {
							label = "  Pause  "
						}
						return material.Button(th, &g.play, label).Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
					layout.Rigid(material.Button(th, &g.next, "  >  ").Layout),
					layout.Rigid(layout.Spacer{Width: unit.Dp(20)}.Layout),
					layout.Rigid(material.Button(th, &g.slower, " - ").Layout),
					layout.Rigid(layout.Spacer{Width: unit.Dp(4)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						fps := float64(time.Second) / float64(g.playSpeed)
						lbl := material.Body2(th, fmt.Sprintf("%.1f fps", fps))
						lbl.Color = color.NRGBA{R: 200, G: 200, B: 200, A: 255}
						return layout.UniformInset(unit.Dp(4)).Layout(gtx, lbl.Layout)
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(4)}.Layout),
					layout.Rigid(material.Button(th, &g.faster, " + ").Layout),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(material.Button(th, &g.refresh, "Aktualisieren").Layout),
				)
			})
		}),
	)
}
