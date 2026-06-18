package main

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type vacuumState struct {
	fromEd widget.Editor
	toEd   widget.Editor

	previewBtn widget.Clickable
	deleteBtn  widget.Clickable
	confirmBtn widget.Clickable
	cancelBtn  widget.Clickable
	vacuumBtn  widget.Clickable
	refreshBtn widget.Clickable

	totalCount int64
	totalSize  int64

	previewCount int64
	previewSize  int64
	previewDone  bool
	confirming   bool

	statusMsg string
	statusErr bool
}

func newVacuumState() *vacuumState {
	v := &vacuumState{}
	v.fromEd.SingleLine = true
	v.fromEd.Filter = "0123456789-"
	v.toEd.SingleLine = true
	v.toEd.Filter = "0123456789-"
	v.loadTotals()
	return v
}

func (v *vacuumState) loadTotals() {
	if c, s, err := dbStats(); err == nil {
		v.totalCount = c
		v.totalSize = s
	}
}

// parseDateBound parses "YYYY-MM-DD". An empty string means open-ended:
// epoch for the lower bound, now for the upper bound. For the upper bound a
// given day is extended to its last millisecond so the whole day is included.
func parseDateBound(s string, upper bool) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		if upper {
			return time.Now().UnixMilli(), nil
		}
		return 0, nil
	}
	t, err := time.ParseInLocation("2006-01-02", s, time.Local)
	if err != nil {
		return 0, fmt.Errorf("Datum %q ungueltig (Format JJJJ-MM-TT)", s)
	}
	if upper {
		t = t.Add(24*time.Hour - time.Millisecond)
	}
	return t.UnixMilli(), nil
}

func (v *vacuumState) rangeBounds() (from, to int64, err error) {
	from, err = parseDateBound(v.fromEd.Text(), false)
	if err != nil {
		return
	}
	to, err = parseDateBound(v.toEd.Text(), true)
	if err != nil {
		return
	}
	if from > to {
		err = fmt.Errorf("'Von' liegt nach 'Bis'")
	}
	return
}

func drawVacuumPanel(gtx layout.Context, th *material.Theme, v *vacuumState) layout.Dimensions {
	if v.refreshBtn.Clicked(gtx) {
		v.loadTotals()
		v.previewDone = false
		v.confirming = false
		v.statusMsg = ""
	}

	if v.previewBtn.Clicked(gtx) {
		v.confirming = false
		from, to, err := v.rangeBounds()
		if err != nil {
			v.statusMsg = err.Error()
			v.statusErr = true
			v.previewDone = false
		} else if c, s, err := dbCountRange(from, to); err != nil {
			v.statusMsg = err.Error()
			v.statusErr = true
			v.previewDone = false
		} else {
			v.previewCount = c
			v.previewSize = s
			v.previewDone = true
			v.statusMsg = ""
		}
	}

	if v.deleteBtn.Clicked(gtx) && v.previewDone && v.previewCount > 0 {
		v.confirming = true
	}
	if v.cancelBtn.Clicked(gtx) {
		v.confirming = false
	}
	if v.confirmBtn.Clicked(gtx) && v.confirming {
		from, to, err := v.rangeBounds()
		if err != nil {
			v.statusMsg = err.Error()
			v.statusErr = true
		} else if deleted, err := dbDeleteRange(from, to); err != nil {
			v.statusMsg = err.Error()
			v.statusErr = true
		} else {
			v.statusMsg = fmt.Sprintf("%d Screenshots geloescht.", deleted)
			v.statusErr = false
			v.loadTotals()
		}
		v.confirming = false
		v.previewDone = false
	}

	if v.vacuumBtn.Clicked(gtx) {
		if err := dbVacuum(); err != nil {
			v.statusMsg = err.Error()
			v.statusErr = true
		} else {
			v.statusMsg = "Datenbank komprimiert."
			v.statusErr = false
			v.loadTotals()
		}
	}

	return layout.UniformInset(unit.Dp(20)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.H6(th, "Aufraeumen")
				lbl.Color = color.NRGBA{R: 220, G: 220, B: 230, A: 255}
				return lbl.Layout(gtx)
			}),
			layout.Rigid(gap(10)),

			// Current DB stats
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.Body1(th, fmt.Sprintf("Gespeichert: %d Screenshots  -  %s",
					v.totalCount, formatBytes(v.totalSize)))
				lbl.Color = color.NRGBA{R: 180, G: 180, B: 190, A: 255}
				return lbl.Layout(gtx)
			}),
			layout.Rigid(gap(6)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				txt := "Automatische Loeschung: deaktiviert (siehe Einstellungen)"
				if cfg.RetentionDays > 0 {
					txt = fmt.Sprintf("Automatische Loeschung: aelter als %d Tage (taeglich)", cfg.RetentionDays)
				}
				lbl := material.Body2(th, txt)
				lbl.Color = color.NRGBA{R: 130, G: 130, B: 140, A: 255}
				return lbl.Layout(gtx)
			}),
			layout.Rigid(gap(18)),

			// Manual range deletion
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.Body1(th, "Bereich manuell loeschen")
				lbl.Color = color.NRGBA{R: 200, G: 200, B: 210, A: 255}
				return lbl.Layout(gtx)
			}),
			layout.Rigid(gap(8)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, field(th, "Von (JJJJ-MM-TT, leer = Anfang)", &v.fromEd)),
					layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
					layout.Flexed(1, field(th, "Bis (JJJJ-MM-TT, leer = heute)", &v.toEd)),
				)
			}),
			layout.Rigid(gap(10)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return material.Button(th, &v.previewBtn, "Vorschau").Layout(gtx)
			}),

			// Preview result + delete / confirm
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !v.previewDone {
					return layout.Dimensions{}
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(gap(12)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						lbl := material.Body1(th, fmt.Sprintf("Im Bereich: %d Screenshots  -  %s",
							v.previewCount, formatBytes(v.previewSize)))
						lbl.Color = color.NRGBA{R: 200, G: 200, B: 210, A: 255}
						return lbl.Layout(gtx)
					}),
					layout.Rigid(gap(8)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if v.previewCount == 0 {
							lbl := material.Body2(th, "Nichts zu loeschen.")
							lbl.Color = color.NRGBA{R: 130, G: 130, B: 140, A: 255}
							return lbl.Layout(gtx)
						}
						if v.confirming {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									lbl := material.Body2(th, fmt.Sprintf("Wirklich %d loeschen?", v.previewCount))
									lbl.Color = color.NRGBA{R: 230, G: 150, B: 90, A: 255}
									return lbl.Layout(gtx)
								}),
								layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									b := material.Button(th, &v.confirmBtn, "Ja, loeschen")
									b.Background = color.NRGBA{R: 170, G: 50, B: 50, A: 255}
									return b.Layout(gtx)
								}),
								layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
								layout.Rigid(material.Button(th, &v.cancelBtn, "Abbrechen").Layout),
							)
						}
						b := material.Button(th, &v.deleteBtn, "Loeschen")
						b.Background = color.NRGBA{R: 170, G: 50, B: 50, A: 255}
						return b.Layout(gtx)
					}),
				)
			}),

			// Spacer pushes the maintenance section and status to the bottom.
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: gtx.Constraints.Min}
			}),

			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if v.statusMsg == "" {
					return layout.Dimensions{}
				}
				lbl := material.Body2(th, v.statusMsg)
				if v.statusErr {
					lbl.Color = color.NRGBA{R: 220, G: 80, B: 80, A: 255}
				} else {
					lbl.Color = color.NRGBA{R: 90, G: 190, B: 110, A: 255}
				}
				return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, lbl.Layout)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(material.Button(th, &v.vacuumBtn, "Datenbank komprimieren").Layout),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(material.Button(th, &v.refreshBtn, "Aktualisieren").Layout),
				)
			}),
		)
	})
}
