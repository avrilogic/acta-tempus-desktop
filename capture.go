package main

import (
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/kbinani/screenshot"
)

func recorder(cfg Config, pauseCh <-chan struct{}, stopCh <-chan struct{}, restartCh <-chan Config, onUpdate func(count int, paused bool)) error {
	sessionDir := filepath.Join(cfg.OutputDir, time.Now().Format("2006-01-02_15-04-05"))
	if err := os.MkdirAll(sessionDir, 0755); err != nil {
		return fmt.Errorf("session-verzeichnis erstellen: %w", err)
	}

	numDisplays := screenshot.NumActiveDisplays()
	monitors := cfg.Monitors
	if len(monitors) == 0 {
		for i := range numDisplays {
			monitors = append(monitors, i)
		}
	} else {
		for _, m := range monitors {
			if m < 0 || m >= numDisplays {
				return fmt.Errorf("monitor %d nicht verfuegbar (verfuegbar: 0-%d)", m, numDisplays-1)
			}
		}
	}

	ticker := time.NewTicker(time.Duration(cfg.IntervalSeconds) * time.Second)
	defer ticker.Stop()

	var count int
	paused := false
	prevSamples := make(map[int][]float32)
	onUpdate(count, paused)

	for {
		select {
		case <-stopCh:
			return nil
		case newCfg := <-restartCh:
			cfg = newCfg
			ticker.Reset(time.Duration(cfg.IntervalSeconds) * time.Second)
			prevSamples = make(map[int][]float32)
		case <-pauseCh:
			paused = !paused
			onUpdate(count, paused)
		case t := <-ticker.C:
			if paused {
				continue
			}

			imgs := make([]*image.RGBA, len(monitors))
			anyChanged := cfg.ChangeThreshold <= 0

			for i, m := range monitors {
				bounds := screenshot.GetDisplayBounds(m)
				img, err := screenshot.CaptureRect(bounds)
				if err != nil {
					continue
				}
				imgs[i] = img

				if cfg.ChangeThreshold > 0 {
					sample := downsample(img, 64, 64)
					prev, seen := prevSamples[m]
					if !seen || rmse(prev, sample) >= cfg.ChangeThreshold {
						anyChanged = true
					}
					prevSamples[m] = sample
				}
			}

			if !anyChanged {
				continue
			}

			ts := t.Format("150405")

			if cfg.StitchMonitors && len(imgs) > 1 {
				combined := stitchImages(imgs)
				if err := saveJPEG(filepath.Join(sessionDir, ts+".jpg"), combined, cfg.JpegQuality); err == nil {
					count++
				}
			} else {
				for i, img := range imgs {
					if img == nil {
						continue
					}
					path := filepath.Join(sessionDir, fmt.Sprintf("%s_m%d.jpg", ts, monitors[i]))
					if err := saveJPEG(path, img, cfg.JpegQuality); err == nil {
						count++
					}
				}
			}

			onUpdate(count, paused)
		}
	}
}

// downsample reduziert img auf targetW x targetH via Box-Filter (Graustufen).
func downsample(img *image.RGBA, targetW, targetH int) []float32 {
	b := img.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	pix := img.Pix
	stride := img.Stride
	result := make([]float32, targetW*targetH)

	for ty := range targetH {
		for tx := range targetW {
			x0, x1 := tx*srcW/targetW, (tx+1)*srcW/targetW
			y0, y1 := ty*srcH/targetH, (ty+1)*srcH/targetH
			var sum float32
			var count int
			for y := y0; y < y1; y++ {
				row := (b.Min.Y+y)*stride + b.Min.X*4
				for x := x0; x < x1; x++ {
					off := row + x*4
					sum += float32(pix[off])*0.299 + float32(pix[off+1])*0.587 + float32(pix[off+2])*0.114
					count++
				}
			}
			if count > 0 {
				result[ty*targetW+tx] = sum / float32(count)
			}
		}
	}
	return result
}

func rmse(a, b []float32) float64 {
	n := min(len(a), len(b))
	var sum float64
	for i := range n {
		d := float64(a[i] - b[i])
		sum += d * d
	}
	return math.Sqrt(sum / float64(n))
}

func stitchImages(imgs []*image.RGBA) image.Image {
	totalW, maxH := 0, 0
	for _, img := range imgs {
		if img == nil {
			continue
		}
		b := img.Bounds()
		totalW += b.Dx()
		if b.Dy() > maxH {
			maxH = b.Dy()
		}
	}
	combined := image.NewRGBA(image.Rect(0, 0, totalW, maxH))
	x := 0
	for _, img := range imgs {
		if img == nil {
			continue
		}
		b := img.Bounds()
		draw.Draw(combined, image.Rect(x, 0, x+b.Dx(), b.Dy()), img, b.Min, draw.Src)
		x += b.Dx()
	}
	return combined
}

func saveJPEG(path string, img image.Image, quality int) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return jpeg.Encode(f, img, &jpeg.Options{Quality: quality})
}
