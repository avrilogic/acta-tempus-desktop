// Package capture takes the screenshots.
package capture

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"math"
	"time"

	"screen-dvr/internal/config"
	"screen-dvr/internal/db"
	"screen-dvr/internal/eventlog"
	"screen-dvr/internal/state"
	"screen-dvr/internal/winapi"

	"github.com/kbinani/screenshot"
	xdraw "golang.org/x/image/draw"
)

// Run records until stopCh delivers. onSaved gets the number of screenshots
// since the start.
func Run(cfg config.Config, stopCh <-chan struct{}, restartCh <-chan config.Config, onSaved func(count int)) error {
	sessionName := time.Now().Format("2006-01-02_15-04-05")
	sessionID, err := db.NewSession(sessionName)
	if err != nil {
		return fmt.Errorf("datenbank-session erstellen: %w", err)
	}
	eventlog.Add("Sitzung gestartet: %s", sessionName)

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
	eventlog.Add("%d Monitor(e) aktiv, Intervall %ds", len(monitors), cfg.IntervalSeconds)

	ticker := time.NewTicker(time.Duration(cfg.IntervalSeconds) * time.Second)
	defer ticker.Stop()

	var count int
	prevSamples := make(map[int][]float32)
	monUnavailable := make(map[int]bool) // logs once per state-transition per monitor
	var noMonitorStreak int
	var captureBackoffUntil time.Time
	for {
		select {
		case <-stopCh:
			return nil

		case newCfg := <-restartCh:
			cfg = newCfg
			sessionName = time.Now().Format("2006-01-02_15-04-05")
			if id, err := db.NewSession(sessionName); err == nil {
				sessionID = id
			}
			ticker.Reset(time.Duration(cfg.IntervalSeconds) * time.Second)
			prevSamples = make(map[int][]float32)
			eventlog.Add("Einstellungen geaendert: Intervall %ds, Qualitaet %d, Schwelle %.1f",
				cfg.IntervalSeconds, cfg.JpegQuality, cfg.ChangeThreshold)

		case t := <-ticker.C:
			if state.IsPaused() {
				continue
			}
			if cfg.IdleTimeoutMinutes > 0 && winapi.IdleMs() > uint32(cfg.IdleTimeoutMinutes)*60*1000 {
				continue
			}
			if !cfg.InSchedule(t) {
				continue
			}

			// Backoff nur wenn gar kein Monitor erreichbar war.
			if !captureBackoffUntil.IsZero() && t.Before(captureBackoffUntil) {
				continue
			}

			imgs := make([]*image.RGBA, len(monitors))
			anyChanged := cfg.ChangeThreshold <= 0
			newSamples := make(map[int][]float32)

			for i, m := range monitors {
				bounds := screenshot.GetDisplayBounds(m)
				img, err := screenshot.CaptureRect(bounds)
				if err != nil || img == nil {
					// Einmaliger Retry nach kurzer Pause (Standby-Wakeup).
					time.Sleep(300 * time.Millisecond)
					img, err = screenshot.CaptureRect(bounds)
				}
				if err != nil || img == nil {
					// Nur bei Zustandswechsel loggen, nicht jeden Tick.
					if !monUnavailable[m] {
						eventlog.Add("Mon %d nicht verfuegbar: %v", m, err)
						monUnavailable[m] = true
					}
					continue
				}
				if monUnavailable[m] {
					eventlog.Add("Mon %d wieder verfuegbar", m)
					monUnavailable[m] = false
				}
				imgs[i] = img

				if cfg.ChangeThreshold > 0 {
					sample := downsample(img, 64, 64)
					newSamples[m] = sample
					prev, seen := prevSamples[m]
					if !seen || rmse(prev, sample) >= cfg.ChangeThreshold {
						anyChanged = true
					} else {
						eventlog.Add("Mon %d: keine Aenderung (RMSE %.2f)", m, rmse(prev, sample))
					}
				}
			}

			// Zaehle wieviele Monitore tatsaechlich erfasst wurden.
			capturedCount := 0
			for _, img := range imgs {
				if img != nil {
					capturedCount++
				}
			}

			// Backoff nur wenn absolut nichts erfasst wurde.
			if capturedCount == 0 {
				noMonitorStreak++
				backoff := time.Duration(min(noMonitorStreak*3, 30)) * time.Second
				captureBackoffUntil = t.Add(backoff)
				eventlog.Add("Kein Monitor erreichbar (#%d) - warte %.0fs", noMonitorStreak, backoff.Seconds())
				continue
			}
			if noMonitorStreak > 0 {
				eventlog.Add("Capture wiederhergestellt (%d Monitor(e))", capturedCount)
				noMonitorStreak = 0
				captureBackoffUntil = time.Time{}
			}

			if !anyChanged {
				continue
			}

			windowTitle, processName := winapi.ActiveWindowInfo()
			saved := false

			if cfg.StitchMonitors && capturedCount > 1 {
				combined := maybeDownscale(stitchImages(imgs), cfg.ScaleFactor)
				b := combined.Bounds()
				var buf bytes.Buffer
				if err := jpeg.Encode(&buf, combined, &jpeg.Options{Quality: cfg.JpegQuality}); err == nil {
					if err := db.Insert(sessionID, t, windowTitle, processName, capturedCount, b.Dx(), b.Dy(), buf.Bytes()); err == nil {
						count++
						saved = true
						eventlog.Add("Gespeichert: %s - %s", processName, windowTitle)
					} else {
						eventlog.Add("DB-Fehler: %v", err)
					}
				}
			} else {
				for i, img := range imgs {
					if img == nil {
						continue
					}
					scaled := maybeDownscale(img, cfg.ScaleFactor)
					b := scaled.Bounds()
					var buf bytes.Buffer
					if err := jpeg.Encode(&buf, scaled, &jpeg.Options{Quality: cfg.JpegQuality}); err == nil {
						if err := db.Insert(sessionID, t, windowTitle, processName, 1, b.Dx(), b.Dy(), buf.Bytes()); err == nil {
							count++
							saved = true
							eventlog.Add("Mon %d: %s - %s", monitors[i], processName, windowTitle)
						} else {
							eventlog.Add("DB-Fehler Mon %d: %v", monitors[i], err)
						}
					}
				}
			}

			if saved {
				for m, s := range newSamples {
					prevSamples[m] = s
				}
				onSaved(count)
			}
		}
	}
}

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

// maybeDownscale skaliert img gleichmaessig um den Faktor scale (0 < scale <= 1).
// Gibt das Original zurueck wenn scale >= 1.0.
func maybeDownscale(img image.Image, scale float64) image.Image {
	if scale >= 1.0 {
		return img
	}
	b := img.Bounds()
	newW := int(float64(b.Dx()) * scale)
	newH := int(float64(b.Dy()) * scale)
	if newW < 1 {
		newW = 1
	}
	if newH < 1 {
		newH = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, newW, newH))
	xdraw.BiLinear.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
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
