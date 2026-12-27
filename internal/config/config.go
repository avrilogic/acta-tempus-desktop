// Package config reads, checks and writes config.yaml.
package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config is the content of config.yaml. The JSON names are what the web UI
// reads and writes.
type Config struct {
	IntervalSeconds    int     `yaml:"interval_seconds" json:"intervalSeconds"`
	OutputDir          string  `yaml:"output_dir" json:"outputDir"`
	JpegQuality        int     `yaml:"jpeg_quality" json:"jpegQuality"`
	Monitors           []int   `yaml:"monitors" json:"monitors"`
	ChangeThreshold    float64 `yaml:"change_threshold" json:"changeThreshold"`
	StitchMonitors     bool    `yaml:"stitch_monitors" json:"stitchMonitors"`
	ScaleFactor        float64 `yaml:"scale_factor" json:"scaleFactor"`
	IdleTimeoutMinutes int     `yaml:"idle_timeout_minutes" json:"idleTimeoutMinutes"`
	RetentionDays      int     `yaml:"retention_days" json:"retentionDays"`
	ScheduleEnabled    bool    `yaml:"schedule_enabled" json:"scheduleEnabled"`
	ScheduleDays       []int   `yaml:"schedule_days" json:"scheduleDays"` // 0=So..6=Sa
	ScheduleFrom       string  `yaml:"schedule_from" json:"scheduleFrom"` // "08:00"
	ScheduleTo         string  `yaml:"schedule_to" json:"scheduleTo"`     // "18:00"

	// ActivityRetentionDays is how long the recorded times (program, window
	// title, start, end) stay; they are tiny and outlive the images.
	ActivityRetentionDays int `yaml:"activity_retention_days" json:"activityRetentionDays"`
	// BlockGapMinutes splits the day into blocks: a pause this long ends one.
	BlockGapMinutes int `yaml:"block_gap_minutes" json:"blockGapMinutes"`
	// BlockMinMinutes is the shortest block; shorter ones join a neighbour.
	BlockMinMinutes int `yaml:"block_min_minutes" json:"blockMinMinutes"`
	// ActaURL is the ActaTempus server. The API key is not in this file but
	// in the Windows Credential Manager.
	ActaURL string `yaml:"acta_url" json:"actaUrl"`
	// ActaSignedIn: the key came from signing in, so the program may give it
	// back. One that a person made and entered stays theirs.
	ActaSignedIn bool `yaml:"acta_signed_in" json:"-"`
	// ActaShareDay: agents of the person may read the day from this computer.
	// It is for one connection and off again with the next.
	ActaShareDay bool `yaml:"acta_share_day" json:"-"`
	// ActaShareAsked: the person said yes or no to that. Until then the program
	// asks, once for each connection.
	ActaShareAsked bool `yaml:"acta_share_asked" json:"-"`
}

// Default returns the settings of a fresh installation.
func Default() Config {
	return Config{
		IntervalSeconds:       2,
		OutputDir:             "screenshots",
		JpegQuality:           50,
		Monitors:              []int{},
		ChangeThreshold:       4.0,
		StitchMonitors:        true,
		ScaleFactor:           1.0,
		IdleTimeoutMinutes:    5,
		RetentionDays:         30,
		ScheduleEnabled:       false,
		ScheduleDays:          []int{1, 2, 3, 4, 5},
		ScheduleFrom:          "08:00",
		ScheduleTo:            "18:00",
		ActivityRetentionDays: 365,
		BlockGapMinutes:       5,
		BlockMinMinutes:       5,
		ActaURL:               "https://app.actatempus.eu",
	}
}

// Load reads path over the defaults, so keys a file does not have yet keep
// their default.
func Load(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	return cfg, yaml.Unmarshal(data, &cfg)
}

// Save writes c to path.
func Save(path string, c Config) error {
	data, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// Validate says in German what is wrong with c, or returns nil.
func (c Config) Validate() error {
	switch {
	case c.IntervalSeconds < 1 || c.IntervalSeconds > 3600:
		return errors.New("Das Intervall muss zwischen 1 und 3600 Sekunden liegen.")
	case c.JpegQuality < 1 || c.JpegQuality > 100:
		return errors.New("Die JPEG-Qualität muss zwischen 1 und 100 liegen.")
	case c.ChangeThreshold < 0:
		return errors.New("Die Änderungsschwelle darf nicht negativ sein.")
	case strings.TrimSpace(c.OutputDir) == "":
		return errors.New("Der Ordner für die Aufnahmen fehlt.")
	case c.ScaleFactor < 0.1 || c.ScaleFactor > 1:
		return errors.New("Die Skalierung muss zwischen 0,1 und 1 liegen.")
	case c.IdleTimeoutMinutes < 0:
		return errors.New("Die Inaktivität darf nicht negativ sein.")
	case c.RetentionDays < 0 || c.ActivityRetentionDays < 0:
		return errors.New("Die Aufbewahrung darf nicht negativ sein.")
	case c.BlockGapMinutes < 1 || c.BlockGapMinutes > 240:
		return errors.New("Die Pause zwischen Blöcken muss zwischen 1 und 240 Minuten liegen.")
	case c.BlockMinMinutes < 1 || c.BlockMinMinutes > 240:
		return errors.New("Die Mindestlänge eines Blocks muss zwischen 1 und 240 Minuten liegen.")
	}
	for _, d := range c.ScheduleDays {
		if d < 0 || d > 6 {
			return fmt.Errorf("Wochentag %d gibt es nicht (0 = Sonntag bis 6 = Samstag).", d)
		}
	}
	from, okFrom := parseHHMM(c.ScheduleFrom)
	to, okTo := parseHHMM(c.ScheduleTo)
	if !okFrom || !okTo {
		return errors.New("Der Zeitplan braucht Uhrzeiten im Format HH:MM.")
	}
	if c.ScheduleEnabled && from >= to {
		return errors.New("Im Zeitplan muss „von“ vor „bis“ liegen.")
	}
	return nil
}

// InSchedule reports whether the recorder may run at now.
func (c Config) InSchedule(now time.Time) bool {
	if !c.ScheduleEnabled {
		return true
	}
	from, _ := parseHHMM(c.ScheduleFrom)
	to, _ := parseHHMM(c.ScheduleTo)
	mins := now.Hour()*60 + now.Minute()
	for _, d := range c.ScheduleDays {
		if d == int(now.Weekday()) {
			return mins >= from && mins < to
		}
	}
	return false
}

func parseHHMM(s string) (minutes int, ok bool) {
	t, err := time.Parse("15:04", strings.TrimSpace(s))
	if err != nil {
		return 0, false
	}
	return t.Hour()*60 + t.Minute(), true
}
