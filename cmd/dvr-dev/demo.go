package main

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

	xdraw "golang.org/x/image/draw"

	"screen-dvr/internal/db"
	"screen-dvr/internal/tracker"
)

// fillDemo writes two weeks of made-up work into an empty database, so nobody
// needs real screenshots to work on the UI or to make pictures for the README.
func fillDemo() error {
	type part struct {
		min            int
		process, title string
	}
	morning := []part{
		{12, "OUTLOOK.EXE", "Posteingang - Outlook"},
		{48, "Code.exe", "+page.svelte - acta-tempus - Visual Studio Code"},
		{9, "chrome.exe", "SvelteKit Dokumentation - Google Chrome"},
		{41, "Code.exe", "layout.css - acta-tempus - Visual Studio Code"},
		{-20, "", ""},
		{55, "Code.exe", "tracker.go - screen-dvr - Visual Studio Code"},
		{14, "WindowsTerminal.exe", "go test ./..."},
	}
	afternoon := []part{
		{35, "ms-teams.exe", "Besprechung Website | Microsoft Teams"},
		{62, "Code.exe", "index.html - website - Visual Studio Code"},
		{18, "chrome.exe", "Entwurf Startseite - Google Chrome"},
		{-12, "", ""},
		{38, "Code.exe", "blocks.go - screen-dvr - Visual Studio Code"},
	}
	session, err := db.NewSession("demo")
	if err != nil {
		return err
	}
	now := time.Now()
	for back := 13; back >= 0; back-- {
		d := now.AddDate(0, 0, -back)
		if wd := d.Weekday(); back > 1 && (wd == time.Saturday || wd == time.Sunday) {
			continue
		}
		for half, parts := range [][]part{morning, afternoon} {
			at := time.Date(d.Year(), d.Month(), d.Day(), 8+5*half, (back*7)%25, 0, 0, time.Local)
			for i, p := range parts {
				minutes := p.min
				if minutes < 0 {
					at = at.Add(time.Duration(-minutes) * time.Minute)
					continue
				}
				minutes += (back*(i+3))%11 - 5
				end := at.Add(time.Duration(minutes) * time.Minute)
				id, err := db.Activity{}.Begin(at, tracker.Sample{Process: p.process, Title: p.title})
				if err != nil {
					return err
				}
				if err := (db.Activity{}).Extend(id, end); err != nil {
					return err
				}
				if back < 5 {
					for t := at; t.Before(end); t = t.Add(4 * time.Minute) {
						data := demoShot(p.process, p.title, t)
						if err := db.Insert(session, t, p.title, p.process, 0, 960, 540, data); err != nil {
							return err
						}
					}
				}
				at = end
			}
		}
	}
	return nil
}

func demoShot(process, title string, at time.Time) []byte {
	small := image.NewRGBA(image.Rect(0, 0, 320, 180))
	fill := func(r image.Rectangle, c color.Color) {
		draw.Draw(small, r, image.NewUniform(c), image.Point{}, draw.Src)
	}
	fill(small.Bounds(), color.RGBA{0x24, 0x32, 0x44, 0xff})
	fill(image.Rect(14, 14, 306, 158), color.RGBA{0xf7, 0xf9, 0xfc, 0xff})
	fill(image.Rect(14, 14, 306, 30), color.RGBA{0x2b, 0x6c, 0xb0, 0xff})
	for i := range 8 {
		w := 60 + (i*53+at.Minute()*7)%190
		fill(image.Rect(24, 42+i*13, 24+w, 47+i*13), color.RGBA{0xcb, 0xd5, 0xe1, 0xff})
	}
	text := func(x, y int, s string, c color.Color) {
		d := font.Drawer{Dst: small, Src: image.NewUniform(c), Face: basicfont.Face7x13, Dot: fixed.P(x, y)}
		d.DrawString(s)
	}
	text(20, 26, process, color.White)
	text(20, 174, at.Format("15:04")+"  "+title[:min(len(title), 34)], color.White)
	big := image.NewRGBA(image.Rect(0, 0, 960, 540))
	xdraw.NearestNeighbor.Scale(big, big.Bounds(), small, small.Bounds(), draw.Src, nil)
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, big, &jpeg.Options{Quality: 70})
	return buf.Bytes()
}
