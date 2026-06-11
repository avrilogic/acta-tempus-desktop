package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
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

	var mw *walk.MainWindow
	if err := (MainWindow{
		AssignTo: &mw,
		Visible:  false,
		MinSize:  Size{Width: 1, Height: 1},
	}).Create(); err != nil {
		fmt.Fprintln(os.Stderr, "hauptfenster erstellen:", err)
		os.Exit(1)
	}

	if err := setupTray(mw); err != nil {
		fmt.Fprintln(os.Stderr, "tray einrichten:", err)
		os.Exit(1)
	}

	mw.Run()
}
