// Package programs keeps the icons of the programs that were in front, as PNG
// in the database, so the UI has them at once and also for a program that is
// gone by now.
package programs

import (
	"bytes"
	"image/png"
	"strings"
	"sync"
	"time"

	"screen-dvr/internal/db"
	"screen-dvr/internal/eventlog"
	"screen-dvr/internal/winapi"
)

const (
	// size is enough for 32 px on a screen at 200 %.
	size = 64
	// maxAge is how long an icon stays before it is read again: programs
	// change theirs with an update.
	maxAge = 30 * 24 * time.Hour
)

// Icons reads each program's icon once per start.
type Icons struct {
	mu   sync.Mutex
	seen map[string]bool
}

// See says that the program at path is in front. It returns at once; reading
// a new icon goes on beside it.
func (i *Icons) See(path string) {
	if path == "" {
		return
	}
	i.mu.Lock()
	known := i.seen[path]
	if i.seen == nil {
		i.seen = map[string]bool{}
	}
	i.seen[path] = true
	i.mu.Unlock()
	if !known {
		go refresh(path)
	}
}

func refresh(path string) {
	process := strings.ToLower(winapi.ExeName(path))
	at, err := db.IconSavedAt(process)
	if err == nil && time.Since(at) > maxAge {
		err = save(process, path)
	}
	if err != nil {
		eventlog.Add("Programmsymbol: %v", err)
	}
}

func save(process, path string) error {
	img, err := winapi.Icon(path, size)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	return db.SaveIcon(process, buf.Bytes())
}

// Fill gets the icons of recorded programs that have none yet, as far as they
// are running now. The others follow when they come to the front again.
func Fill() {
	missing, err := db.ProgramsWithoutIcon()
	if err != nil {
		eventlog.Add("Programmsymbole: %v", err)
		return
	}
	if len(missing) == 0 {
		return
	}
	running, err := winapi.RunningExes()
	if err != nil {
		eventlog.Add("Programmsymbole: %v", err)
		return
	}
	for _, process := range missing {
		if path := running[process]; path != "" {
			if err := save(process, path); err != nil {
				eventlog.Add("Programmsymbol: %v", err)
			}
		}
	}
}
