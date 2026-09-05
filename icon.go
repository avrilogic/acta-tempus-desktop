package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"math"
)

// makeIconICO erstellt ein ICO-formatiertes Binary (32x32, 32bpp BGRA DIB).
// fyne.io/systray schreibt die Bytes auf Windows in eine Tempfile ohne
// Extension und laedt sie mit LoadImage(IMAGE_ICON) - das unterstuetzt nur
// echtes ICO-Format, kein PNG.
func makeIconICO(circle color.RGBA) []byte {
	const size = 32

	img := image.NewRGBA(image.Rect(0, 0, size, size))

	bg := color.RGBA{R: 40, G: 40, B: 40, A: 255}
	for y := range size {
		for x := range size {
			img.SetRGBA(x, y, bg)
		}
	}

	cx, cy := float64(size)/2, float64(size)/2
	r := float64(size)/2 - 4
	for y := range size {
		for x := range size {
			dx := float64(x) - cx
			dy := float64(y) - cy
			if math.Sqrt(dx*dx+dy*dy) <= r {
				img.SetRGBA(x, y, circle)
			}
		}
	}

	// AND-Maske: DWORD-aligned, eine Zeile = ceil(size/32)*4 Bytes
	andRowBytes := ((size + 31) / 32) * 4
	andSize := size * andRowBytes
	dibPixelSize := size * size * 4
	totalDIB := 40 + dibPixelSize + andSize

	var buf bytes.Buffer
	le := binary.LittleEndian

	// ICONDIR (6 Bytes)
	buf.Write([]byte{0, 0, 1, 0, 1, 0}) // reserved=0, type=1(ICO), count=1

	// ICONDIRENTRY (16 Bytes)
	binary.Write(&buf, le, byte(size))       // bWidth
	binary.Write(&buf, le, byte(size))       // bHeight
	binary.Write(&buf, le, byte(0))          // bColorCount
	binary.Write(&buf, le, byte(0))          // bReserved
	binary.Write(&buf, le, uint16(1))        // wPlanes
	binary.Write(&buf, le, uint16(32))       // wBitCount
	binary.Write(&buf, le, uint32(totalDIB)) // dwBytesInRes
	binary.Write(&buf, le, uint32(6+16))     // dwImageOffset

	// BITMAPINFOHEADER (40 Bytes)
	binary.Write(&buf, le, uint32(40))           // biSize
	binary.Write(&buf, le, int32(size))          // biWidth
	binary.Write(&buf, le, int32(size*2))        // biHeight (doppelt fuer ICO: XOR+AND)
	binary.Write(&buf, le, uint16(1))            // biPlanes
	binary.Write(&buf, le, uint16(32))           // biBitCount
	binary.Write(&buf, le, uint32(0))            // biCompression (BI_RGB)
	binary.Write(&buf, le, uint32(dibPixelSize)) // biSizeImage
	binary.Write(&buf, le, int32(0))             // biXPelsPerMeter
	binary.Write(&buf, le, int32(0))             // biYPelsPerMeter
	binary.Write(&buf, le, uint32(0))            // biClrUsed
	binary.Write(&buf, le, uint32(0))            // biClrImportant

	// XOR-Maske: Pixeldaten von unten nach oben, BGRA
	for y := size - 1; y >= 0; y-- {
		for x := range size {
			c := img.RGBAAt(x, y)
			buf.WriteByte(c.B)
			buf.WriteByte(c.G)
			buf.WriteByte(c.R)
			buf.WriteByte(c.A)
		}
	}

	// AND-Maske: alles 0 (Icon vollstaendig opak)
	for range andSize {
		buf.WriteByte(0)
	}

	return buf.Bytes()
}

var (
	iconRecordingPNG = makeIconICO(color.RGBA{R: 220, G: 50, B: 50, A: 255})
	iconPausedPNG    = makeIconICO(color.RGBA{R: 230, G: 180, B: 0, A: 255})
)
