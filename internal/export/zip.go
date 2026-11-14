package export

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"screen-dvr/internal/db"
	"screen-dvr/internal/eventlog"
)

// ZIPAll exports all screenshots to a timestamped ZIP in outputDir.
func ZIPAll(outputDir string) {
	go func() {
		entries, err := db.List()
		if err != nil {
			eventlog.Add("ZIP-Export: DB-Fehler: %v", err)
			return
		}
		if len(entries) == 0 {
			eventlog.Add("ZIP-Export: keine Screenshots vorhanden")
			return
		}

		ts := time.Now().Format("2006-01-02_15-04-05")
		outPath := filepath.Join(outputDir, fmt.Sprintf("export_%s.zip", ts))

		f, err := os.Create(outPath)
		if err != nil {
			eventlog.Add("ZIP-Export: Datei erstellen fehlgeschlagen: %v", err)
			return
		}
		defer f.Close()

		zw := zip.NewWriter(f)
		defer zw.Close()

		written := 0
		for _, e := range entries {
			data, err := db.LoadJPEG(e.ID)
			if err != nil {
				continue
			}
			tsFmt := e.CapturedAt.Local().Format("2006-01-02_15-04-05")
			proc := sanitizeFilename(strings.TrimSuffix(e.ProcessName, ".exe"))
			name := fmt.Sprintf("%s_%s.jpg", tsFmt, proc)
			w, err := zw.Create(name)
			if err != nil {
				continue
			}
			w.Write(data)
			written++
		}

		eventlog.Add("ZIP-Export: %d Screenshots -> %s", written, outPath)
	}()
}

func sanitizeFilename(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			return '_'
		}
		return r
	}, s)
}
