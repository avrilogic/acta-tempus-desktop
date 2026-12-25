// Package tracker records which window is in front, from when until when. It
// runs beside the image recorder: images are only stored when the screen
// changes, so counting them would lose the time in which someone reads.
package tracker

import (
	"context"
	"strings"
	"time"
	"unicode"
)

const (
	// Every is how often the window in front is looked at.
	Every = 2 * time.Second
	// saveEvery bounds what a crash can lose.
	saveEvery = 10 * time.Second
	// maxGap ends a segment: the computer slept or the process stood still.
	maxGap = 30 * time.Second
)

// Sample is what is in front at one moment.
type Sample struct {
	Process string
	Title   string
}

// Store keeps the segments.
type Store interface {
	// Begin adds a segment that starts and, for now, ends at start.
	Begin(start time.Time, s Sample) (id int64, err error)
	// Extend moves the end of a segment.
	Extend(id int64, end time.Time) error
	// Trim removes every recorded time after at.
	Trim(at time.Time) error
}

// Tracker turns samples into segments.
type Tracker struct {
	store Store
	onErr func(error)

	open     bool
	id       int64
	cur      Sample
	lastSeen time.Time
	saved    time.Time
}

// New returns a tracker that writes to store and reports errors to onErr.
func New(store Store, onErr func(error)) *Tracker {
	return &Tracker{store: store, onErr: onErr}
}

func (t *Tracker) check(err error) {
	if err != nil && t.onErr != nil {
		t.onErr(err)
	}
}

// Observe says that s is in front at now.
func (t *Tracker) Observe(now time.Time, s Sample) {
	s.Title = CleanTitle(s.Title)
	if t.open && (now.Sub(t.lastSeen) > maxGap || now.Before(t.lastSeen)) {
		t.close(t.lastSeen)
	}
	if t.open && s == t.cur {
		t.lastSeen = now
		if now.Sub(t.saved) >= saveEvery {
			t.check(t.store.Extend(t.id, now))
			t.saved = now
		}
		return
	}
	if t.open {
		t.close(now)
	}
	id, err := t.store.Begin(now, s)
	if err != nil {
		t.check(err)
		return
	}
	t.open, t.id, t.cur, t.lastSeen, t.saved = true, id, s, now, now
}

// Stop ends the recording at at. An earlier at takes time back: whoever has
// been away for five minutes stopped working at the last key press.
func (t *Tracker) Stop(at time.Time) {
	if !t.open {
		return
	}
	if at.Before(t.lastSeen) {
		t.open = false
		t.check(t.store.Extend(t.id, t.lastSeen))
		t.check(t.store.Trim(at))
		return
	}
	t.close(t.lastSeen)
}

func (t *Tracker) close(end time.Time) {
	t.open = false
	t.check(t.store.Extend(t.id, end))
}

// State is one look at the computer.
type State struct {
	Sample
	// Idle is the time since the last key press or mouse move.
	Idle time.Duration
	// Active is false while the recorder is paused or outside its schedule.
	Active bool
	// IdleLimit ends the recording after this much idle time; 0 never does.
	IdleLimit time.Duration
}

// Step applies one look.
func (t *Tracker) Step(now time.Time, s State) {
	switch {
	case !s.Active || locked(s.Sample):
		t.Stop(now)
	case s.IdleLimit > 0 && s.Idle >= s.IdleLimit:
		t.Stop(now.Add(-s.Idle))
	default:
		t.Observe(now, s.Sample)
	}
}

// Run looks at the computer until ctx ends.
func (t *Tracker) Run(ctx context.Context, look func() State) {
	tick := time.NewTicker(Every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			t.Stop(time.Now())
			return
		case <-tick.C:
			// Round(0) drops the monotonic clock: it stands still while the
			// computer sleeps, the wall clock does not.
			t.Step(time.Now().Round(0), look())
		}
	}
}

// locked reports the lock screen, or no window at all.
func locked(s Sample) bool {
	return s == Sample{} || strings.EqualFold(s.Process, "LockApp.exe") ||
		strings.EqualFold(s.Process, "LogonUI.exe")
}

// CleanTitle removes what changes in a title without the work changing: the
// spinner of a terminal program and a counter of unread messages in front.
// Otherwise a running spinner would start a new segment every two seconds.
func CleanTitle(title string) string {
	s := strings.TrimSpace(title)
	for {
		before := s
		s = strings.TrimLeftFunc(s, func(r rune) bool {
			return unicode.IsSpace(r) || unicode.Is(unicode.So, r) || strings.ContainsRune("*·•●○", r)
		})
		if strings.HasPrefix(s, "(") {
			if end := strings.IndexByte(s, ')'); end > 1 && isCount(s[1:end]) {
				s = s[end+1:]
			}
		}
		if s == before {
			break
		}
	}
	if s == "" {
		return strings.TrimSpace(title)
	}
	return s
}

func isCount(s string) bool {
	s = strings.TrimSuffix(s, "+")
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
