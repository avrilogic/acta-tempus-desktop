package main

import (
	"flag"
	"fmt"
	"os"

	"fyne.io/systray"
)

var (
	cfg       Config
	pauseCh   = make(chan struct{}, 1)
	stopCh    = make(chan struct{}, 1)
	restartCh = make(chan Config, 1)
)

func main() {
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

	systray.Run(onReady, onExit)
}
