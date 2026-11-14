// Package state holds what tray, main window and recorder share at runtime:
// the current configuration, the pause state and the channels that steer the
// recorder.
package state

import (
	"sync"

	"screen-dvr/internal/config"
)

// ConfigFile is where the settings view saves the configuration, relative to
// the working directory.
const ConfigFile = "config.yaml"

// Channels to the recorder loop (capture.Run).
var (
	PauseCh       = make(chan struct{}, 1)
	StopCh        = make(chan struct{}, 1)
	RestartCh     = make(chan config.Config, 1)
	HotkeyPauseCh = make(chan struct{}, 1)
)

var (
	mu  sync.Mutex
	cfg config.Config

	pauseMu   sync.Mutex
	paused    bool
	listeners []func(paused bool)
)

// Config returns a copy of the current configuration.
func Config() config.Config {
	mu.Lock()
	defer mu.Unlock()
	return cfg
}

// SetConfig replaces the current configuration. It does not notify the
// recorder; send on RestartCh for that.
func SetConfig(c config.Config) {
	mu.Lock()
	cfg = c
	mu.Unlock()
}

// OnPauseChange registers fn to run after every TogglePause, in the order of
// registration. Register before the first toggle can happen.
func OnPauseChange(fn func(paused bool)) {
	pauseMu.Lock()
	listeners = append(listeners, fn)
	pauseMu.Unlock()
}

// TogglePause flips the recording pause state. It is safe to call from any
// goroutine (tray loop, hotkey, or the main window sidebar) and keeps the
// recorder, the tray icon and the open window in sync.
func TogglePause() {
	pauseMu.Lock()
	paused = !paused
	p := paused
	fns := append([]func(bool){}, listeners...)
	pauseMu.Unlock()

	PauseCh <- struct{}{}

	for _, fn := range fns {
		fn(p)
	}
}

// IsPaused reports whether recording is paused.
func IsPaused() bool {
	pauseMu.Lock()
	defer pauseMu.Unlock()
	return paused
}
