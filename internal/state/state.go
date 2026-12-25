// Package state holds what tray, web UI, recorder and time tracker share at
// runtime: the configuration, the pause and what the recorder is doing.
package state

import (
	"sync"

	"screen-dvr/internal/config"
)

// ConfigFile is where the settings are saved, relative to the working
// directory.
const ConfigFile = "config.yaml"

// Channels to the recorder loop (capture.Run).
var (
	StopCh    = make(chan struct{}, 1)
	restartCh = make(chan config.Config, 1)
)

// Mode is what the recorder does right now.
type Mode string

// The modes.
const (
	Recording Mode = "recording"
	Paused    Mode = "paused"
	Idle      Mode = "idle"     // nobody at the computer
	OffHours  Mode = "schedule" // outside the schedule
	Failed    Mode = "error"
)

// Status is the recorder as the UI shows it.
type Status struct {
	Mode    Mode   `json:"mode"`
	Session int    `json:"session"` // screenshots since the start
	Error   string `json:"error,omitempty"`
}

var (
	mu        sync.Mutex
	cfg       config.Config
	paused    bool
	away      Mode // Idle, OffHours or ""
	session   int
	failure   string
	last      Status
	listeners []func(Status)
)

// Config returns a copy of the current configuration.
func Config() config.Config {
	mu.Lock()
	defer mu.Unlock()
	return cfg
}

// SetConfig replaces the current configuration.
func SetConfig(c config.Config) {
	mu.Lock()
	cfg = c
	mu.Unlock()
}

// Restart tells the recorder to go on with c. It never blocks: a
// configuration that was not picked up yet is replaced.
func Restart(c config.Config) {
	for {
		select {
		case restartCh <- c:
			return
		default:
		}
		select {
		case <-restartCh:
		default:
		}
	}
}

// Restarts delivers what Restart sends.
func Restarts() <-chan config.Config { return restartCh }

// OnChange registers fn to run after every change of the status, in the order
// of registration. Register before the recorder starts.
func OnChange(fn func(Status)) {
	mu.Lock()
	listeners = append(listeners, fn)
	mu.Unlock()
}

// Now returns the status.
func Now() Status {
	mu.Lock()
	defer mu.Unlock()
	return status()
}

func status() Status {
	s := Status{Mode: Recording, Session: session, Error: failure}
	switch {
	case failure != "":
		s.Mode = Failed
	case paused:
		s.Mode = Paused
	case away != "":
		s.Mode = away
	}
	return s
}

// update changes the state and tells the listeners when the status differs.
func update(change func()) {
	mu.Lock()
	change()
	s := status()
	same := s == last
	last = s
	fns := listeners
	mu.Unlock()
	if same {
		return
	}
	for _, fn := range fns {
		fn(s)
	}
}

// SetPaused pauses or resumes recording.
func SetPaused(p bool) { update(func() { paused = p }) }

// TogglePause flips the pause.
func TogglePause() { update(func() { paused = !paused }) }

// IsPaused reports whether recording is paused.
func IsPaused() bool {
	mu.Lock()
	defer mu.Unlock()
	return paused
}

// SetAway says why nothing is recorded although nobody paused: Idle, OffHours
// or "" when recording.
func SetAway(m Mode) { update(func() { away = m }) }

// SetSession sets the number of screenshots since the start.
func SetSession(n int) { update(func() { session = n }) }

// SetFailure says that the recorder stopped with an error.
func SetFailure(msg string) { update(func() { failure = msg }) }
