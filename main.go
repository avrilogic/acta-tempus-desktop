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

	// F-08: delete old screenshots on startup.
	if cfg.RetentionDays > 0 {
		if deleted, err := dbCleanup(cfg.RetentionDays); err != nil {
			fmt.Fprintf(os.Stderr, "retention cleanup: %v\n", err)
		} else if deleted > 0 {
			fmt.Fprintf(os.Stderr, "retention: %d alte Screenshots geloescht\n", deleted)
		}
	}

	// Periodischer Retention-Cleanup einmal taeglich, solange die App laeuft.
	go func() {
		t := time.NewTicker(24 * time.Hour)
		defer t.Stop()
		for range t.C {
			if cfg.RetentionDays > 0 {
				dbCleanup(cfg.RetentionDays)
			}
		}
	}()

	systray.Run(onReady, onExit)
}
