package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"time"

	"gioui.org/app"
	"gioui.org/font/gofont"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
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
	loaded      int64
	imgSrc      paint.ImageOp
	loadErr     string

	// F-03: live search
	searchEd  widget.Editor
	lastQuery string

	// F-01: calendar
	calYear    int
	calMonth   time.Month
	calPrevBtn widget.Clickable
	calNextBtn widget.Clickable
	calDayBtns [42]widget.Clickable
	calDayIdx  map[string]int // "2006-01-02" -> first entry index

	// F-02: scrubbar
	dayEntries []int // entry indices for the current entry's day
	scrubTag   byte  // event tag for pointer input on the scrubbar

	// controls
	prev    widget.Clickable
	next    widget.Clickable
	play    widget.Clickable
	faster  widget.Clickable
	slower  widget.Clickable
	refresh widget.Clickable
}

func buildDayIndex(entries []DBScreenshot) map[string]int {
	m := make(map[string]int)
	for i, e := range entries {
		day := e.CapturedAt.Local().Format("2006-01-02")
		if _, exists := m[day]; !exists {
			m[day] = i
		}
	}
	return m
}

func updateDayEntries(g *galleryState) {
	g.dayEntries = nil
	if len(g.entries) == 0 || g.idx < 0 || g.idx >= len(g.entries) {
		return
	}
	day := g.entries[g.idx].CapturedAt.Local().Format("2006-01-02")
	for i, e := range g.entries {
		if e.CapturedAt.Local().Format("2006-01-02") == day {
			g.dayEntries = append(g.dayEntries, i)
		}
	}
}

func newGalleryState() *galleryState {
	now := time.Now()
	g := &galleryState{
		playSpeed: 500 * time.Millisecond,
		calYear:   now.Year(),
		calMonth:  now.Month(),
	}
	g.searchEd.SingleLine = true
	if entries, err := dbList(); err == nil {
		g.entries = entries
		g.calDayIdx = buildDayIndex(entries)
	}
	if len(g.entries) > 0 {
		g.idx = len(g.entries) - 1
	}
	updateDayEntries(g)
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
			app.Size(unit.Dp(1100), unit.Dp(720)),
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

				// F-03: live search - re-query when text changes
				if q := g.searchEd.Text(); q != g.lastQuery {
					g.lastQuery = q
					if entries, err := dbListFiltered(q); err == nil {
						g.entries = entries
						g.calDayIdx = buildDayIndex(entries)
						n = len(entries)
						if g.idx >= n {
							g.idx = n - 1
						}
						if g.idx < 0 {
							g.idx = 0
						}
						g.loadCurrent()
						updateDayEntries(g)
					}
				}

				if g.prev.Clicked(gtx) && n > 0 {
					g.idx = (g.idx - 1 + n) % n
					g.loadCurrent()
					updateDayEntries(g)
				}
				if g.next.Clicked(gtx) && n > 0 {
					g.idx = (g.idx + 1) % n
					g.loadCurrent()
					updateDayEntries(g)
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
					if entries, err := dbListFiltered(g.lastQuery); err == nil {
						g.entries = entries
						g.calDayIdx = buildDayIndex(entries)
						n = len(entries)
						if n > 0 && g.idx >= n {
							g.idx = n - 1
						}
						g.loadCurrent()
						updateDayEntries(g)
					}
				}
				if g.playing && n > 0 && time.Now().After(g.nextAdvance) {
					g.idx = (g.idx + 1) % n
					g.loadCurrent()
					updateDayEntries(g)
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

	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		// Search bar
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{
				Top: unit.Dp(6), Bottom: unit.Dp(4),
				Left: unit.Dp(12), Right: unit.Dp(12),
			}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						lbl := material.Body2(th, "Suche:")
						lbl.Color = color.NRGBA{R: 160, G: 160, B: 160, A: 255}
						return lbl.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
					layout.Flexed(1, material.Editor(th, &g.searchEd, "Fenstertitel oder Prozessname...").Layout),
				)
			})
		}),

		// Middle: info+image+scrubbar | calendar
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				// Left: info + image + scrubbar
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					var infoLine1, infoLine2 string
					if total == 0 {
						infoLine1 = "Keine Screenshots - Aktualisieren druecken"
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

					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{
								Top: unit.Dp(4), Bottom: unit.Dp(4),
								Left: unit.Dp(12), Right: unit.Dp(8),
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
						// F-02: Timeline Scrubbar
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return drawScrubbar(gtx, th, g)
						}),
					)
				}),

				// Right: Calendar (F-01)
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					calW := gtx.Dp(190)
					gtx.Constraints = layout.Exact(image.Pt(calW, gtx.Constraints.Max.Y))
					return drawCalendar(gtx, th, g)
				}),
			)
		}),

		// Controls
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

// F-02: Timeline Scrubbar - click or drag to jump to any screenshot in the current day.
func drawScrubbar(gtx layout.Context, _ *material.Theme, g *galleryState) layout.Dimensions {
	barH := gtx.Dp(20)
	barW := gtx.Constraints.Max.X
	sz := image.Pt(barW, barH)

	const margin = 4
	trackW := barW - 2*margin

	// Consume pointer events from the previous frame.
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &g.scrubTag,
			Kinds:  pointer.Press | pointer.Drag,
		})
		if !ok {
			break
		}
		if pe, ok := ev.(pointer.Event); ok && trackW > 0 && len(g.dayEntries) >= 2 {
			scrubSeek(g, float64(pe.Position.X), float64(trackW))
		}
	}

	// Register the hit area so we receive events next frame.
	area := clip.Rect{Max: sz}.Push(gtx.Ops)
	event.Op(gtx.Ops, &g.scrubTag)
	area.Pop()

	// Background.
	paint.FillShape(gtx.Ops, color.NRGBA{R: 30, G: 30, B: 30, A: 255},
		clip.Rect{Max: sz}.Op())

	if len(g.dayEntries) < 2 || len(g.entries) == 0 {
		return layout.Dimensions{Size: sz}
	}

	entries := g.entries
	dayIdx := g.dayEntries
	t0 := entries[dayIdx[0]].CapturedAt
	t1 := entries[dayIdx[len(dayIdx)-1]].CapturedAt
	span := t1.Sub(t0)
	if span <= 0 {
		return layout.Dimensions{Size: sz}
	}

	for _, di := range dayIdx {
		frac := float64(entries[di].CapturedAt.Sub(t0)) / float64(span)
		x := margin + int(frac*float64(trackW))
		c := color.NRGBA{R: 70, G: 110, B: 170, A: 200}
		if di == g.idx {
			c = color.NRGBA{R: 220, G: 70, B: 70, A: 255}
		}
		paint.FillShape(gtx.Ops, c,
			clip.Rect{Min: image.Pt(x, 2), Max: image.Pt(x+2, barH-2)}.Op())
	}

	return layout.Dimensions{Size: sz}
}

func scrubSeek(g *galleryState, x, trackW float64) {
	entries := g.entries
	dayIdx := g.dayEntries
	t0 := entries[dayIdx[0]].CapturedAt
	t1 := entries[dayIdx[len(dayIdx)-1]].CapturedAt
	span := t1.Sub(t0)
	if span <= 0 {
		return
	}
	const margin = 4
	frac := (x - margin) / trackW
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	target := t0.Add(time.Duration(float64(span) * frac))
	bestIdx := dayIdx[0]
	bestDiff := absDur(target.Sub(entries[dayIdx[0]].CapturedAt))
	for _, di := range dayIdx[1:] {
		if d := absDur(target.Sub(entries[di].CapturedAt)); d < bestDiff {
			bestDiff = d
			bestIdx = di
		}
	}
	if bestIdx != g.idx {
		g.idx = bestIdx
		g.loadCurrent()
		updateDayEntries(g)
	}
}

func absDur(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

// F-01: Calendar widget
func drawCalendar(gtx layout.Context, th *material.Theme, g *galleryState) layout.Dimensions {
	// Handle navigation
	if g.calPrevBtn.Clicked(gtx) {
		g.calMonth--
		if g.calMonth < time.January {
			g.calMonth = time.December
			g.calYear--
		}
	}
	if g.calNextBtn.Clicked(gtx) {
		g.calMonth++
		if g.calMonth > time.December {
			g.calMonth = time.January
			g.calYear++
		}
	}

	firstOfMonth := time.Date(g.calYear, g.calMonth, 1, 0, 0, 0, 0, time.Local)
	daysInMonth := time.Date(g.calYear, g.calMonth+1, 0, 0, 0, 0, 0, time.Local).Day()
	// Monday-first: (weekday + 6) % 7 maps Sun=0 -> offset 6, Mon=1 -> 0, etc.
	startOffset := (int(firstOfMonth.Weekday()) + 6) % 7
	today := time.Now().Local().Format("2006-01-02")

	var currentDay string
	if len(g.entries) > 0 && g.idx >= 0 && g.idx < len(g.entries) {
		currentDay = g.entries[g.idx].CapturedAt.Local().Format("2006-01-02")
	}

	monthLabel := firstOfMonth.Format("Jan 2006")

	// Build all calendar rows as flex children
	rows := make([]layout.FlexChild, 0, 10)

	// Month nav header
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(smallBtn(th, &g.calPrevBtn, "<")),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				lbl := material.Body2(th, monthLabel)
				lbl.Color = color.NRGBA{R: 200, G: 200, B: 200, A: 255}
				return layout.Center.Layout(gtx, lbl.Layout)
			}),
			layout.Rigid(smallBtn(th, &g.calNextBtn, ">")),
		)
	}))
	rows = append(rows, layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout))

	// Weekday headers
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		headers := [7]string{"Mo", "Di", "Mi", "Do", "Fr", "Sa", "So"}
		cols := make([]layout.FlexChild, 7)
		for i, h := range headers {
			h := h
			cols[i] = layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				lbl := material.Body2(th, h)
				lbl.Color = color.NRGBA{R: 120, G: 120, B: 120, A: 255}
				return layout.Center.Layout(gtx, lbl.Layout)
			})
		}
		return layout.Flex{}.Layout(gtx, cols...)
	}))
	rows = append(rows, layout.Rigid(layout.Spacer{Height: unit.Dp(2)}.Layout))

	// Day rows (6 weeks max)
	for r := 0; r < 6; r++ {
		r := r
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			cols := make([]layout.FlexChild, 7)
			for c := 0; c < 7; c++ {
				c := c
				cellIdx := r*7 + c
				dayNum := cellIdx - startOffset + 1
				cols[c] = layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if dayNum < 1 || dayNum > daysInMonth {
						return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(26))}
					}
					dayStr := time.Date(g.calYear, g.calMonth, dayNum, 0, 0, 0, 0, time.Local).Format("2006-01-02")
					_, hasData := g.calDayIdx[dayStr]
					isCurrent := dayStr == currentDay
					isToday := dayStr == today

					if g.calDayBtns[cellIdx].Clicked(gtx) && hasData {
						g.idx = g.calDayIdx[dayStr]
						g.loadCurrent()
						updateDayEntries(g)
					}

					return drawCalCell(gtx, th, &g.calDayBtns[cellIdx],
						fmt.Sprintf("%d", dayNum), hasData, isCurrent, isToday)
				})
			}
			return layout.Flex{}.Layout(gtx, cols...)
		}))
	}

	rows = append(rows, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}))

	// Days-with-data count
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(4)}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				lbl := material.Body2(th, fmt.Sprintf("%d Tage gespeichert", len(g.calDayIdx)))
				lbl.Color = color.NRGBA{R: 100, G: 100, B: 100, A: 255}
				return layout.Center.Layout(gtx, lbl.Layout)
			})
	}))

	return layout.UniformInset(unit.Dp(6)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func drawCalCell(gtx layout.Context, th *material.Theme, btn *widget.Clickable, label string, hasData, isCurrent, isToday bool) layout.Dimensions {
	cellSz := image.Pt(gtx.Constraints.Max.X, gtx.Dp(26))

	if !hasData {
		// Non-clickable: render as plain, greyed-out text.
		gtx.Constraints = layout.Exact(cellSz)
		lbl := material.Body2(th, label)
		if isToday {
			lbl.Color = color.NRGBA{R: 90, G: 90, B: 90, A: 255}
		} else {
			lbl.Color = color.NRGBA{R: 50, G: 50, B: 50, A: 255}
		}
		return layout.Center.Layout(gtx, lbl.Layout)
	}

	return material.Clickable(gtx, btn, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(cellSz)

		var bg color.NRGBA
		switch {
		case isCurrent:
			bg = color.NRGBA{R: 200, G: 60, B: 60, A: 255}
		case isToday:
			bg = color.NRGBA{R: 50, G: 100, B: 50, A: 255}
		default:
			bg = color.NRGBA{R: 40, G: 70, B: 140, A: 200}
		}
		paint.FillShape(gtx.Ops, bg, clip.Rect{Max: cellSz}.Op())

		lbl := material.Body2(th, label)
		lbl.Color = color.NRGBA{R: 220, G: 220, B: 220, A: 255}
		return layout.Center.Layout(gtx, lbl.Layout)
	})
}

func smallBtn(th *material.Theme, btn *widget.Clickable, label string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{
			Left: unit.Dp(2), Right: unit.Dp(2),
		}.Layout(gtx, material.Button(th, btn, label).Layout)
	}
}
