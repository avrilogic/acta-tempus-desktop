package main

import (
	"fmt"
	"log"
	"os"
	"runtime/debug"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
)

func init() {
	f, err := os.OpenFile("session-recorder.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err == nil {
		log.SetOutput(f)
		log.SetFlags(log.Ltime | log.Lshortfile)
	}
}

func openSettings(owner walk.Form) {
	var dlg *walk.Dialog
	var intervalEdit *walk.NumberEdit
	var qualityEdit *walk.NumberEdit
	var thresholdEdit *walk.NumberEdit
	var outputEdit *walk.LineEdit
	var stitchCheck *walk.CheckBox

	Dialog{
		AssignTo: &dlg,
		Title:    "Session Recorder - Einstellungen",
		MinSize:  Size{Width: 400, Height: 0},
		Layout: Grid{
			Columns: 2,
			Margins: Margins{Left: 14, Top: 14, Right: 14, Bottom: 14},
			Spacing: 8,
		},
		Children: []Widget{

			Label{Text: "Intervall (Sekunden):"},
			NumberEdit{
				AssignTo: &intervalEdit,
				Value:    float64(cfg.IntervalSeconds),
				MinValue: 1,
				MaxValue: 3600,
				Decimals: 0,
				ToolTipText: "Wie oft ein Screenshot aufgenommen wird",
			},

			Label{Text: "JPEG-Qualitaet (1-100):"},
			NumberEdit{
				AssignTo: &qualityEdit,
				Value:    float64(cfg.JpegQuality),
				MinValue: 1,
				MaxValue: 100,
				Decimals: 0,
				ToolTipText: "Hoeher = besser, aber groessere Dateien. 50 ist ein guter Kompromiss.",
			},

			Label{Text: "Aenderungsschwelle (0=aus):"},
			NumberEdit{
				AssignTo: &thresholdEdit,
				Value:    cfg.ChangeThreshold,
				MinValue: 0,
				MaxValue: 100,
				Decimals: 1,
				ToolTipText: "0 = immer speichern. Hoeher = nur bei groesseren Aenderungen speichern (spart Speicher).",
			},

			Label{Text: "Ausgabe-Verzeichnis:"},
			LineEdit{
				AssignTo:    &outputEdit,
				Text:        cfg.OutputDir,
				ToolTipText: "Ordner in dem die Sessions gespeichert werden",
			},

			Label{Text: "Monitore zusammenfuehren:"},
			CheckBox{
				AssignTo:    &stitchCheck,
				Checked:     cfg.StitchMonitors,
				ToolTipText: "Alle Monitore in eine Datei pro Screenshot zusammenfuehren",
			},

			VSpacer{ColumnSpan: 2, Size: 4},

			Composite{
				ColumnSpan: 2,
				Layout:     HBox{MarginsZero: true},
				Children: []Widget{
					HSpacer{},
					PushButton{
						Text:    "Speichern",
						MinSize: Size{Width: 90},
						OnClicked: func() {
							defer func() {
								if r := recover(); r != nil {
									log.Printf("PANIC in Speichern: %v\n%s", r, debug.Stack())
									walk.MsgBox(dlg, "Interner Fehler",
										fmt.Sprintf("Unerwarteter Fehler:\n%v\n\nDetails in session-recorder.log", r),
										walk.MsgBoxIconError|walk.MsgBoxOK)
								}
							}()
							log.Println("Speichern geklickt")
							cfg.IntervalSeconds = int(intervalEdit.Value())
							cfg.JpegQuality = int(qualityEdit.Value())
							cfg.ChangeThreshold = thresholdEdit.Value()
							cfg.OutputDir = outputEdit.Text()
							cfg.StitchMonitors = stitchCheck.Checked()
							log.Printf("Neue config: %+v", cfg)

							if err := SaveConfig("config.yaml", cfg); err != nil {
								walk.MsgBox(dlg, "Fehler",
									fmt.Sprintf("Konnte config.yaml nicht speichern:\n%v", err),
									walk.MsgBoxIconError|walk.MsgBoxOK)
								return
							}
							log.Println("Config gespeichert, sende auf restartCh")
							restartCh <- cfg
							log.Println("restartCh gesendet, rufe dlg.Accept()")
							dlg.Accept()
							log.Println("dlg.Accept() zurueck")
						},
					},
					PushButton{
						Text:      "Abbrechen",
						MinSize:   Size{Width: 90},
						OnClicked: func() { dlg.Cancel() },
					},
				},
			},
		},
	}.Run(owner)
}
