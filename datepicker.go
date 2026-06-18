package main

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// datePicker is a reusable inline calendar date picker. The selected date is
// exposed via t/hasDate. Call update(gtx) before layout(gtx, ...) each frame.
type datePicker struct {
	t       time.Time // normalized to local midnight when hasDate
	hasDate bool
	open    bool

	toggle    widget.Clickable
	prevMonth widget.Clickable
	nextMonth widget.Clickable
	clearBtn  widget.Clickable
	dayBtns   [42]widget.Clickable

	viewYear  int
	viewMonth time.Month
	inited    bool
}

func (d *datePicker) setDate(t time.Time) {
	y, m, day := t.Date()
	d.t = time.Date(y, m, day, 0, 0, 0, 0, time.Local)
	d.hasDate = true
	d.viewYear = y
	d.viewMonth = m
	d.inited = true
}

func (d *datePicker) clearDate() {
	d.hasDate = false
	d.t = time.Time{}
}

func (d *datePicker) ensureInit() {
	if d.inited {
		return
	}
	now := time.Now()
	d.viewYear = now.Year()
	d.viewMonth = now.Month()
	d.inited = true
}

func (d *datePicker) monthGrid() (startOffset, daysInMonth int) {
	first := time.Date(d.viewYear, d.viewMonth, 1, 0, 0, 0, 0, time.Local)
	daysInMonth = time.Date(d.viewYear, d.viewMonth+1, 0, 0, 0, 0, 0, time.Local).Day()
	// Monday-first: Sun=0 -> offset 6, Mon=1 -> 0, etc.
	startOffset = (int(first.Weekday()) + 6) % 7
	return
}

// update processes input from the previous frame; returns true if the
// selected date changed.
func (d *datePicker) update(gtx layout.Context) bool {
	d.ensureInit()
	changed := false

	if d.toggle.Clicked(gtx) {
		d.open = !d.open
	}
	if d.prevMonth.Clicked(gtx) {
		d.viewMonth--
		if d.viewMonth < time.January {
			d.viewMonth = time.December
			d.viewYear--
		}
	}
	if d.nextMonth.Clicked(gtx) {
		d.viewMonth++
		if d.viewMonth > time.December {
			d.viewMonth = time.January
			d.viewYear++
		}
	}
	if d.clearBtn.Clicked(gtx) {
		d.clearDate()
		d.open = false
		changed = true
	}

	startOffset, daysInMonth := d.monthGrid()
	for cellIdx := range d.dayBtns {
		dayNum := cellIdx - startOffset + 1
		if dayNum < 1 || dayNum > daysInMonth {
			continue
		}
		if d.dayBtns[cellIdx].Clicked(gtx) {
			d.setDate(time.Date(d.viewYear, d.viewMonth, dayNum, 0, 0, 0, 0, time.Local))
			d.open = false
			changed = true
		}
	}
	return changed
}

func (d *datePicker) layout(gtx layout.Context, th *material.Theme, placeholder string) layout.Dimensions {
	d.ensureInit()
	label := placeholder
	if d.hasDate {
		label = d.t.Format("2006-01-02")
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			btn := material.Button(th, &d.toggle, label)
			if !d.hasDate {
				btn.Background = color.NRGBA{R: 55, G: 55, B: 62, A: 255}
			}
			return btn.Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !d.open {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return d.drawCalendar(gtx, th)
			})
		}),
	)
}

func (d *datePicker) drawCalendar(gtx layout.Context, th *material.Theme) layout.Dimensions {
	// Cap the calendar width so it doesn't stretch across the whole column.
	if maxW := gtx.Dp(260); gtx.Constraints.Max.X > maxW {
		gtx.Constraints.Max.X = maxW
	}

	startOffset, daysInMonth := d.monthGrid()
	today := time.Now().Local().Format("2006-01-02")
	var sel string
	if d.hasDate {
		sel = d.t.Format("2006-01-02")
	}
	monthLabel := time.Date(d.viewYear, d.viewMonth, 1, 0, 0, 0, 0, time.Local).Format("Jan 2006")

	content := func(gtx layout.Context) layout.Dimensions {
		rows := make([]layout.FlexChild, 0, 10)

		// Header: < Month Year >
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(smallBtn(th, &d.prevMonth, "<")),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					lbl := material.Body2(th, monthLabel)
					lbl.Color = color.NRGBA{R: 210, G: 210, B: 210, A: 255}
					return layout.Center.Layout(gtx, lbl.Layout)
				}),
				layout.Rigid(smallBtn(th, &d.nextMonth, ">")),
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
					lbl := material.Caption(th, h)
					lbl.Color = color.NRGBA{R: 120, G: 120, B: 120, A: 255}
					return layout.Center.Layout(gtx, lbl.Layout)
				})
			}
			return layout.Flex{}.Layout(gtx, cols...)
		}))
		rows = append(rows, layout.Rigid(layout.Spacer{Height: unit.Dp(2)}.Layout))

		// Day rows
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
							return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(24))}
						}
						dayStr := time.Date(d.viewYear, d.viewMonth, dayNum, 0, 0, 0, 0, time.Local).Format("2006-01-02")
						return d.dayCell(gtx, th, &d.dayBtns[cellIdx], dayNum, dayStr == sel, dayStr == today)
					})
				}
				return layout.Flex{}.Layout(gtx, cols...)
			}))
		}

		// Clear row
		rows = append(rows, layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout))
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lbl := material.Caption(th, "Leeren")
			return material.Clickable(gtx, &d.clearBtn, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: unit.Dp(2), Bottom: unit.Dp(2)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					lbl.Color = color.NRGBA{R: 150, G: 150, B: 160, A: 255}
					return layout.Center.Layout(gtx, lbl.Layout)
				})
			})
		}))

		return layout.UniformInset(unit.Dp(8)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
	}

	// Bordered, filled box behind the calendar content.
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			sz := gtx.Constraints.Min
			rect := clip.UniformRRect(image.Rectangle{Max: sz}, gtx.Dp(6))
			paint.FillShape(gtx.Ops, color.NRGBA{R: 34, G: 34, B: 40, A: 255}, rect.Op(gtx.Ops))
			return layout.Dimensions{Size: sz}
		}),
		layout.Stacked(content),
	)
}

func (d *datePicker) dayCell(gtx layout.Context, th *material.Theme, btn *widget.Clickable, dayNum int, selected, today bool) layout.Dimensions {
	cellSz := image.Pt(gtx.Constraints.Max.X, gtx.Dp(24))
	return material.Clickable(gtx, btn, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(cellSz)
		switch {
		case selected:
			paint.FillShape(gtx.Ops, color.NRGBA{R: 60, G: 110, B: 200, A: 255},
				clip.Rect{Max: cellSz}.Op())
		case today:
			paint.FillShape(gtx.Ops, color.NRGBA{R: 50, G: 90, B: 50, A: 255},
				clip.Rect{Max: cellSz}.Op())
		}
		lbl := material.Body2(th, fmt.Sprintf("%d", dayNum))
		lbl.Color = color.NRGBA{R: 220, G: 220, B: 225, A: 255}
		return layout.Center.Layout(gtx, lbl.Layout)
	})
}
