package ui

import (
	"fmt"
	"image/color"
	"time"

	"screen-dvr/internal/db"
	"screen-dvr/internal/state"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type vacuumState struct {
	fromPick datePicker
	toPick   datePicker

	presetBtns [4]widget.Clickable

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

type vacuumPreset struct {
	label string
	apply func(v *vacuumState)
}

func vacuumPresets() []vacuumPreset {
	return []vacuumPreset{
		{"Aelter als 30 Tage", func(v *vacuumState) {
			v.fromPick.clearDate()
			v.toPick.setDate(time.Now().AddDate(0, 0, -30))
		}},
		{"Aelter als 90 Tage", func(v *vacuumState) {
			v.fromPick.clearDate()
			v.toPick.setDate(time.Now().AddDate(0, 0, -90))
		}},
		{"Aelter als 1 Jahr", func(v *vacuumState) {
			v.fromPick.clearDate()
			v.toPick.setDate(time.Now().AddDate(-1, 0, 0))
		}},
		{"Gesamter Zeitraum", func(v *vacuumState) {
			v.fromPick.clearDate()
			v.toPick.clearDate()
		}},
	}
}

func newVacuumState() *vacuumState {
	v := &vacuumState{}
	v.loadTotals()
	return v
}

func (v *vacuumState) loadTotals() {
	if c, s, err := db.Stats(); err == nil {
		v.totalCount = c
		v.totalSize = s
	}
}

// rangeBounds derives inclusive millisecond bounds from the pickers. An unset
// "from" means epoch; an unset "to" means now. A set "to" day is extended to
// its last millisecond so the whole day is included.
func (v *vacuumState) rangeBounds() (from, to int64, err error) {
	if v.fromPick.hasDate {
		from = v.fromPick.t.UnixMilli()
	}
	if v.toPick.hasDate {
		to = v.toPick.t.Add(24*time.Hour - time.Millisecond).UnixMilli()
	} else {
		to = time.Now().UnixMilli()
	}
	if from > to {
		err = fmt.Errorf("'Von' liegt nach 'Bis'")
	}
	return
}

func (v *vacuumState) runPreview() {
	from, to, err := v.rangeBounds()
	if err != nil {
		v.statusMsg = err.Error()
		v.statusErr = true
		v.previewDone = false
		return
	}
	c, s, err := db.CountRange(from, to)
	if err != nil {
		v.statusMsg = err.Error()
		v.statusErr = true
		v.previewDone = false
		return
	}
	v.previewCount = c
	v.previewSize = s
	v.previewDone = true
	v.confirming = false
	v.statusMsg = ""
}

func drawVacuumPanel(gtx layout.Context, th *material.Theme, v *vacuumState) layout.Dimensions {
	// Picker input is processed before layout so the preview reflects the
	// current selection in the same frame.
	if v.fromPick.update(gtx) {
		v.runPreview()
	}
	if v.toPick.update(gtx) {
		v.runPreview()
	}

	presets := vacuumPresets()
	for i := range v.presetBtns {
		if v.presetBtns[i].Clicked(gtx) {
			presets[i].apply(v)
			v.fromPick.open = false
			v.toPick.open = false
			v.runPreview()
		}
	}

	if v.refreshBtn.Clicked(gtx) {
		v.loadTotals()
		v.previewDone = false
		v.confirming = false
		v.statusMsg = ""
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
		} else if deleted, err := db.DeleteRange(from, to); err != nil {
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
		if err := db.Vacuum(); err != nil {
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
					v.totalCount, FormatBytes(v.totalSize)))
				lbl.Color = color.NRGBA{R: 180, G: 180, B: 190, A: 255}
				return lbl.Layout(gtx)
			}),
			layout.Rigid(gap(6)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				txt := "Automatische Loeschung: deaktiviert (siehe Einstellungen)"
				if days := state.Config().RetentionDays; days > 0 {
					txt = fmt.Sprintf("Automatische Loeschung: aelter als %d Tage (taeglich)", days)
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

			// Preset quick-select buttons
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				children := make([]layout.FlexChild, 0, len(presets)*2)
				for i := range presets {
					i := i
					if i > 0 {
						children = append(children, layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout))
					}
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						b := material.Button(th, &v.presetBtns[i], presets[i].label)
						b.Background = color.NRGBA{R: 55, G: 60, B: 75, A: 255}
						b.TextSize = unit.Sp(13)
						return b.Layout(gtx)
					}))
				}
				return layout.Flex{}.Layout(gtx, children...)
			}),
			layout.Rigid(gap(12)),

			// Date pickers (Von / Bis)
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								lbl := material.Body2(th, "Von (leer = Anfang)")
								lbl.Color = color.NRGBA{R: 160, G: 160, B: 170, A: 255}
								return lbl.Layout(gtx)
							}),
							layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return v.fromPick.layout(gtx, th, "Datum waehlen")
							}),
						)
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(16)}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								lbl := material.Body2(th, "Bis (leer = heute)")
								lbl.Color = color.NRGBA{R: 160, G: 160, B: 170, A: 255}
								return lbl.Layout(gtx)
							}),
							layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return v.toPick.layout(gtx, th, "Datum waehlen")
							}),
						)
					}),
				)
			}),

			// Preview result + delete / confirm
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !v.previewDone {
					return layout.Dimensions{}
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(gap(14)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						lbl := material.Body1(th, fmt.Sprintf("Im Bereich: %d Screenshots  -  %s",
							v.previewCount, FormatBytes(v.previewSize)))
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
