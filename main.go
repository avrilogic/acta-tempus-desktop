package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"fyne.io/systray"
)

var (
	cfg           Config
	pauseCh       = make(chan struct{}, 1)
	stopCh        = make(chan struct{}, 1)
	restartCh     = make(chan Config, 1)
	hotkeyPauseCh = make(chan struct{}, 1)
)

func main() {
	if !acquireSingleInstance() {
		os.Exit(0)
	}

	configPath := flag.String("config", "config.yaml", "Pfad zur Konfigurationsdatei")
	interval := flag.Int("interval", 0, "Intervall in Sekunden (ueberschreibt config)")
	flag.Parse()

	var err error
	cfg, err = LoadConfig(*configPath)
	if err != nil {
		if os.IsNotExist(err) {
			cfg = DefaultConfig()
		} else {
			fmt.Fprintln(os.Stderr, "config laden:", err)
			os.Exit(1)
		}
	}
	if *interval > 0 {
		cfg.IntervalSeconds = *interval
	}

	if err := openDB(cfg.OutputDir); err != nil {
		fmt.Fprintln(os.Stderr, "datenbank oeffnen:", err)
		os.Exit(1)
	}
	initLogFile(cfg.OutputDir)

	// F-08: Retention-Cleanup beim Start und danach einmal taeglich. Laeuft im
	// Hintergrund, weil DELETE+VACUUM auf einer grossen DB Minuten dauern kann
	// und das Tray-Icon sonst erst danach erscheint.
	go func() {
		for {
			if cfg.RetentionDays > 0 {
				if _, err := dbCleanup(cfg.RetentionDays); err != nil {
					logAdd("Retention-Cleanup: %v", err)
				}
			}
			time.Sleep(24 * time.Hour)
		}
	}()

	systray.Run(onReady, onExit)
}
