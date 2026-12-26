// Command genicons draws the logo of ActaTempus Desktop and writes every icon file in
// assets/ from one set of shapes: the SVG for README and web UI, a PNG, the app
// icon for the exe and installer, and the two tray icons (recording, paused).
//
//	go run ./tools/genicons            # from the repository root
//
// The logo is a rounded tile in the blue of ActaTempus with a ring that runs counter-clockwise
// (rewind) around a red record dot. Sizes up to 32 px use a bolder variant so
// the ring survives being drawn at 16 px; the tray only ever shows that one.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/image/vector"
)

var (
	colTile  = color.NRGBA{0x1f, 0x5a, 0x9a, 0xff}
	colInk   = color.NRGBA{0xff, 0xff, 0xff, 0xff}
	colRed   = color.NRGBA{0xff, 0x5c, 0x8a, 0xff}
	colAmber = color.NRGBA{0xff, 0xc4, 0x3d, 0xff}
)

// geometry in a 64x64 design space.
type geometry struct {
	ringR, stroke      float64 // ring radius (centre line) and stroke width
	startDeg, endDeg   float64 // ring runs from start to end, counter-clockwise on screen
	arrowHalf, arrowLn float64 // arrowhead half width at its base and length past the ring end
	dotR               float64 // record dot radius
	barW, barH, barGap float64 // pause bars
}

var (
	regular = geometry{ringR: 18, stroke: 4.5, startDeg: -80, endDeg: -20, arrowHalf: 5.4, arrowLn: 6.5, dotR: 8.5, barW: 4.6, barH: 16, barGap: 4}
	bold    = geometry{ringR: 17.5, stroke: 6.5, startDeg: -84, endDeg: -16, arrowHalf: 7, arrowLn: 7.5, dotR: 10, barW: 5.5, barH: 19, barGap: 4.5}
)

type pt struct{ x, y float64 }

// shape is a closed polygon with a fill colour.
type shape struct {
	pts []pt
	col color.NRGBA
}

func polar(c pt, r, deg float64) pt {
	a := deg * math.Pi / 180
	return pt{c.x + r*math.Cos(a), c.y + r*math.Sin(a)}
}

// arc returns points on a circle from deg0 to deg1 (either direction).
func arc(c pt, r, deg0, deg1 float64) []pt {
	n := int(math.Ceil(math.Abs(deg1-deg0)/3)) + 1
	out := make([]pt, 0, n+1)
	for i := 0; i <= n; i++ {
		out = append(out, polar(c, r, deg0+(deg1-deg0)*float64(i)/float64(n)))
	}
	return out
}

func roundedRect(x0, y0, x1, y1, r float64) []pt {
	var p []pt
	p = append(p, arc(pt{x1 - r, y0 + r}, r, -90, 0)...)
	p = append(p, arc(pt{x1 - r, y1 - r}, r, 0, 90)...)
	p = append(p, arc(pt{x0 + r, y1 - r}, r, 90, 180)...)
	p = append(p, arc(pt{x0 + r, y0 + r}, r, 180, 270)...)
	return p
}

func circle(c pt, r float64) []pt { return arc(c, r, 0, 360) }

func rect(x0, y0, x1, y1 float64) []pt {
	return []pt{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}
}

// logo returns the shapes of the logo; paused swaps the dot for pause bars.
func logo(g geometry, paused bool) []shape {
	c := pt{32, 32}
	h := g.stroke / 2
	// Counter-clockwise on screen means a falling angle (y points down), so the
	// long way from startDeg down to endDeg-360.
	s, e := g.startDeg, g.endDeg-360

	// Ring: outer edge forward, round cap at the start, inner edge back. The
	// end needs no cap, the arrowhead sits on it.
	var ring []pt
	ring = append(ring, arc(c, g.ringR+h, s, e)...)
	ring = append(ring, arc(c, g.ringR-h, e, s)...)
	ring = append(ring, arc(polar(c, g.ringR, s), h, s-180, s-360)...)

	// Arrowhead at the end of the ring, pointing along the direction of travel.
	end := polar(c, g.ringR, e)
	travel := (e - 90) * math.Pi / 180
	d := pt{math.Cos(travel), math.Sin(travel)}
	n := pt{-d.y, d.x}
	back := 0.8 // base slightly behind the ring end so no seam shows
	base := pt{end.x - d.x*back, end.y - d.y*back}
	head := []pt{
		{base.x + n.x*g.arrowHalf, base.y + n.y*g.arrowHalf},
		{end.x + d.x*g.arrowLn, end.y + d.y*g.arrowLn},
		{base.x - n.x*g.arrowHalf, base.y - n.y*g.arrowHalf},
	}

	shapes := []shape{
		{roundedRect(2, 2, 62, 62, 14), colTile},
		{ring, colInk},
		{head, colInk},
	}
	if paused {
		x0 := 32 - g.barGap/2 - g.barW
		x1 := 32 + g.barGap/2
		y0, y1 := 32-g.barH/2, 32+g.barH/2
		shapes = append(shapes,
			shape{rect(x0, y0, x0+g.barW, y1), colAmber},
			shape{rect(x1, y0, x1+g.barW, y1), colAmber})
	} else {
		shapes = append(shapes, shape{circle(c, g.dotR), colRed})
	}
	return shapes
}

func render(shapes []shape, size int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	k := float32(size) / 64
	for _, s := range shapes {
		z := vector.NewRasterizer(size, size)
		z.MoveTo(float32(s.pts[0].x)*k, float32(s.pts[0].y)*k)
		for _, p := range s.pts[1:] {
			z.LineTo(float32(p.x)*k, float32(p.y)*k)
		}
		z.ClosePath()
		z.Draw(dst, dst.Bounds(), image.NewUniform(s.col), image.Point{})
	}
	return dst
}

func svg(shapes []shape) string {
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" width="64" height="64">` + "\n")
	for _, s := range shapes {
		b.WriteString(`  <path fill="` + hex(s.col) + `" d="`)
		for i, p := range s.pts {
			cmd := "L"
			if i == 0 {
				cmd = "M"
			}
			fmt.Fprintf(&b, "%s%.2f %.2f", cmd, p.x, p.y)
		}
		b.WriteString("Z\"/>\n")
	}
	b.WriteString("</svg>\n")
	return b.String()
}

func hex(c color.NRGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

func pngBytes(img image.Image) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		log.Fatal(err)
	}
	return b.Bytes()
}

// dib encodes img as the bitmap of an ICO entry: BITMAPINFOHEADER, 32-bit
// BGRA rows bottom-up, then an all-zero AND mask (alpha does the masking).
func dib(img *image.NRGBA) []byte {
	sz := img.Bounds().Dx()
	var b bytes.Buffer
	le := binary.LittleEndian
	andRow := ((sz + 31) / 32) * 4
	for _, v := range []any{
		uint32(40), int32(sz), int32(sz * 2), uint16(1), uint16(32),
		uint32(0), uint32(sz * sz * 4), int32(0), int32(0), uint32(0), uint32(0),
	} {
		binary.Write(&b, le, v)
	}
	for y := sz - 1; y >= 0; y-- {
		for x := 0; x < sz; x++ {
			c := img.NRGBAAt(x, y)
			b.Write([]byte{c.B, c.G, c.R, c.A})
		}
	}
	b.Write(make([]byte, andRow*sz))
	return b.Bytes()
}

// ico packs the images into one .ico; 256 px goes in as PNG, the rest as DIB.
func ico(imgs []*image.NRGBA) []byte {
	var head, body bytes.Buffer
	le := binary.LittleEndian
	binary.Write(&head, le, [3]uint16{0, 1, uint16(len(imgs))})
	offset := 6 + 16*len(imgs)
	for _, img := range imgs {
		sz := img.Bounds().Dx()
		var data []byte
		if sz >= 256 {
			data = pngBytes(img)
		} else {
			data = dib(img)
		}
		dim := byte(sz)
		if sz >= 256 {
			dim = 0
		}
		head.Write([]byte{dim, dim, 0, 0})
		binary.Write(&head, le, uint16(1))
		binary.Write(&head, le, uint16(32))
		binary.Write(&head, le, uint32(len(data)))
		binary.Write(&head, le, uint32(offset))
		offset += len(data)
		body.Write(data)
	}
	return append(head.Bytes(), body.Bytes()...)
}

// variant picks the bold shapes for small sizes.
func variant(size int, paused bool) []shape {
	if size <= 32 {
		return logo(bold, paused)
	}
	return logo(regular, paused)
}

func main() {
	out := flag.String("out", "assets", "Zielordner")
	preview := flag.String("preview", "", "optional: Vorschaubild aller Groessen hierhin schreiben")
	flag.Parse()

	write := func(name string, data []byte) {
		path := filepath.Join(*out, name)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%-22s %6d Bytes\n", path, len(data))
	}

	write("logo.svg", []byte(svg(logo(regular, false))))
	write("../webui/static/favicon.svg", []byte(svg(logo(regular, false))))
	write("logo-256.png", pngBytes(render(logo(regular, false), 256)))

	var app []*image.NRGBA
	for _, sz := range []int{16, 20, 24, 32, 40, 48, 64, 256} {
		app = append(app, render(variant(sz, false), sz))
	}
	write("app.ico", ico(app))

	// The tray loads the icon at the system icon size (32 to 64 px, by DPI)
	// and shrinks it to 16 to 32 px, so every size gets the bold shapes.
	for _, t := range []struct {
		name   string
		paused bool
	}{{"tray-recording.ico", false}, {"tray-paused.ico", true}} {
		var imgs []*image.NRGBA
		for _, sz := range []int{16, 20, 24, 32, 40, 48, 64} {
			imgs = append(imgs, render(logo(bold, t.paused), sz))
		}
		write(t.name, ico(imgs))
	}

	// Preview sheet for checking the small sizes by eye; not part of assets/.
	sheet := image.NewNRGBA(image.Rect(0, 0, 560, 150))
	draw.Draw(sheet, sheet.Bounds(), image.NewUniform(color.NRGBA{0x80, 0x80, 0x80, 0xff}), image.Point{}, draw.Src)
	x := 8
	for _, sz := range []int{128, 64, 48, 32, 24, 20, 16} {
		img := render(variant(sz, false), sz)
		draw.Draw(sheet, image.Rect(x, 8, x+sz, 8+sz), img, image.Point{}, draw.Over)
		p := render(variant(sz, true), sz)
		if sz <= 64 {
			draw.Draw(sheet, image.Rect(x, 80, x+sz, 80+sz), p, image.Point{}, draw.Over)
		}
		x += sz + 10
	}
	if *preview != "" {
		if err := os.WriteFile(*preview, pngBytes(sheet), 0o644); err != nil {
			log.Fatal(err)
		}
	}
}
