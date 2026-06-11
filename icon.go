package main

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
)

func makeIconPNG(circle color.RGBA) []byte {
	const size = 64
	img := image.NewRGBA(image.Rect(0, 0, size, size))

	// Hintergrund: dunkelgrau (sichtbar auf heller und dunkler Taskleiste)
	bg := color.RGBA{R: 40, G: 40, B: 40, A: 255}
	draw.Draw(img, img.Bounds(), &image.Uniform{bg}, image.Point{}, draw.Src)

	// Kreis
	cx, cy := float64(size)/2, float64(size)/2
	r := float64(size)/2 - 6
	for y := range size {
		for x := range size {
			dx := float64(x) - cx
			dy := float64(y) - cy
			if math.Sqrt(dx*dx+dy*dy) <= r {
				img.SetRGBA(x, y, circle)
			}
		}
	}

	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

var (
	iconRecordingPNG = makeIconPNG(color.RGBA{R: 220, G: 50, B: 50, A: 255})
	iconPausedPNG    = makeIconPNG(color.RGBA{R: 230, G: 180, B: 0, A: 255})
)
