package main

import (
	"image"
	"image/color"
	"math"
)

func makeIconImage(clr color.RGBA) image.Image {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	cx, cy := float64(size)/2, float64(size)/2
	r := float64(size)/2 - 1
	for y := range size {
		for x := range size {
			dx := float64(x) - cx
			dy := float64(y) - cy
			if math.Sqrt(dx*dx+dy*dy) <= r {
				img.SetNRGBA(x, y, color.NRGBA(clr))
			}
		}
	}
	return img
}
