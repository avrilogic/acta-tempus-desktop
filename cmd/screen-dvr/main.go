// Command screen-dvr is ActaTempus Desktop: the clock and the calendar of
// ActaTempus on the desktop, also without a connection. It records the screen
// into a SQLite database and notes which window is in front. It lives in the
// Windows notification area.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"screen-dvr/internal/api"
	"screen-dvr/internal/capture"
	"screen-dvr/internal/config"
	"screen-dvr/internal/db"
	"screen-dvr/internal/desktop"
	"screen-dvr/internal/eventlog"
	"screen-dvr/internal/programs"
	"screen-dvr/internal/secret"
	"screen-dvr/internal/state"
	"screen-dvr/internal/tracker"
	"screen-dvr/internal/version"
	"screen-dvr/internal/winapi"
)

func main() {
	quiet := flag.Bool(desktop.AutostartFlag[2:], false, "nur ins Tray, ohne Fenster (Start mit Windows)")
	flag.Parse()
	if err := run(*quiet); err != nil {
		winapi.ShowError(version.Name, err.Error())
		os.Exit(1)
	}
}

func run(quiet bool) error {
	if err := enterBaseDir(); err != nil {
		return err
	}
	ctx, stop := context.WithCancel(context.Background())
	var recording sync.WaitGroup
	app := desktop.New(secret.Store{}, func() {
		stop()
		state.StopCh <- struct{}{}
		waitAtMost(&recording, 3*time.Second)
		db.Close()
	})
	// A second start of this version has ended in desktop.New. What still holds
	// the lock is a version before the rename.
	if !winapi.AcquireSingleInstance() {
		return fmt.Errorf("ScreenDVR läuft noch. Bitte im Infobereich der Taskleiste beenden und %s neu starten.", version.Name)
	}

	cfg, err := config.Load(state.ConfigFile)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("Die Einstellungen in %s sind nicht lesbar: %w", state.ConfigFile, err)
	}
	state.SetConfig(cfg)
	if err := db.Open(cfg.OutputDir); err != nil {
		return fmt.Errorf("Die Datenbank in %s lässt sich nicht öffnen: %w", cfg.OutputDir, err)
	}
	eventlog.Init(cfg.OutputDir)

	recording.Add(2)
	go func() {
		defer recording.Done()
		if err := capture.Run(cfg, state.StopCh, state.Restarts(), state.SetSession); err != nil {
			eventlog.Add("Aufnahme beendet: %v", err)
			state.SetFailure(err.Error())
		}
	}()
	go func() {
		defer recording.Done()
		tracker.New(db.Activity{}, func(err error) { eventlog.Add("Zeiterfassung: %v", err) }).Run(ctx, look)
	}()
	go housekeeping(ctx)

	return app.Run(ctx, quiet)
}

// enterBaseDir makes the folder with config.yaml and the recordings the
// working directory: the current one when it has them, else the one of the
// exe. Windows starts a program from the autostart in a folder of its own.
func enterBaseDir() error {
	for _, name := range []string{state.ConfigFile, filepath.Join("screenshots", "recorder.db")} {
		if _, err := os.Stat(name); err == nil {
			return nil
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return os.Chdir(filepath.Dir(exe))
}

// icons collects what the programs in front look like.
var icons programs.Icons

// look is what the time tracker sees. It also tells the UI why nothing is
// recorded.
func look() tracker.State {
	cfg := state.Config()
	title, path := winapi.ActiveWindow()
	st := tracker.State{
		Sample:    tracker.Sample{Process: winapi.ExeName(path), Title: title},
		Idle:      time.Duration(winapi.IdleMs()) * time.Millisecond,
		IdleLimit: time.Duration(cfg.IdleTimeoutMinutes) * time.Minute,
	}
	inSchedule := cfg.InSchedule(time.Now())
	st.Active = inSchedule && !state.IsPaused()
	if st.Active {
		icons.See(path)
	}
	switch {
	case !inSchedule:
		state.SetAway(state.OffHours)
	case st.IdleLimit > 0 && st.Idle >= st.IdleLimit:
		state.SetAway(state.Idle)
	default:
		state.SetAway("")
	}
	return st
}

// housekeeping estimates the times of old screenshots once, gets missing icons
// and deletes what is too old, now and once a day. It runs beside the start because both can take
// minutes on a large database.
func housekeeping(ctx context.Context) {
	if n, err := db.Backfill(5 * time.Minute); err != nil {
		eventlog.Add("Zeiten aus alten Aufnahmen: %v", err)
	} else if n > 0 {
		eventlog.Add("Zeiten aus alten Aufnahmen geschätzt: %d Abschnitte", n)
	}
	programs.Fill()
	for {
		api.Cleanup(state.Config())
		select {
		case <-ctx.Done():
			return
		case <-time.After(24 * time.Hour):
		}
	}
}

func waitAtMost(wg *sync.WaitGroup, d time.Duration) {
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(d):
	}
}
