// Command screen-dvr records the screen at intervals into a SQLite database
// and lives in the Windows notification area.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"fyne.io/systray"

	"screen-dvr/internal/config"
	"screen-dvr/internal/db"
	"screen-dvr/internal/eventlog"
	"screen-dvr/internal/state"
	"screen-dvr/internal/tray"
	"screen-dvr/internal/ui"
	"screen-dvr/internal/winapi"
)

func main() {
	if !winapi.AcquireSingleInstance() {
		os.Exit(0)
	}

	configPath := flag.String("config", state.ConfigFile, "Pfad zur Konfigurationsdatei")
	interval := flag.Int("interval", 0, "Intervall in Sekunden (ueberschreibt config)")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		if os.IsNotExist(err) {
			cfg = config.Default()
		} else {
			fmt.Fprintln(os.Stderr, "config laden:", err)
			os.Exit(1)
		}
	}
	if *interval > 0 {
		cfg.IntervalSeconds = *interval
	}
	state.SetConfig(cfg)

	if err := db.Open(cfg.OutputDir); err != nil {
		fmt.Fprintln(os.Stderr, "datenbank oeffnen:", err)
		os.Exit(1)
	}
	eventlog.Init(cfg.OutputDir)

	// Tray first, then the window, as before the split into packages.
	state.OnPauseChange(tray.ShowPaused)
	state.OnPauseChange(func(bool) { ui.Invalidate() })

	// F-08: Retention-Cleanup beim Start und danach einmal taeglich. Laeuft im
	// Hintergrund, weil DELETE+VACUUM auf einer grossen DB Minuten dauern kann
	// und das Tray-Icon sonst erst danach erscheint.
	go func() {
		for {
			if days := state.Config().RetentionDays; days > 0 {
				if _, err := db.Cleanup(days); err != nil {
					eventlog.Add("Retention-Cleanup: %v", err)
				}
			}
			time.Sleep(24 * time.Hour)
		}
	}()

	systray.Run(tray.OnReady, tray.OnExit)
}
