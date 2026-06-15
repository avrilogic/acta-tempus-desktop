package main

import (
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	IntervalSeconds    int     `yaml:"interval_seconds"`
	OutputDir          string  `yaml:"output_dir"`
	JpegQuality        int     `yaml:"jpeg_quality"`
	Monitors           []int   `yaml:"monitors"`
	ChangeThreshold    float64 `yaml:"change_threshold"`
	StitchMonitors     bool    `yaml:"stitch_monitors"`
	ScaleFactor        float64 `yaml:"scale_factor"`
	IdleTimeoutMinutes int     `yaml:"idle_timeout_minutes"`
	RetentionDays      int     `yaml:"retention_days"`
	ScheduleEnabled    bool    `yaml:"schedule_enabled"`
	ScheduleDays       []int   `yaml:"schedule_days"`  // 0=So..6=Sa
	ScheduleFrom       string  `yaml:"schedule_from"`  // "08:00"
	ScheduleTo         string  `yaml:"schedule_to"`    // "18:00"
}

func DefaultConfig() Config {
	return Config{
		IntervalSeconds:    2,
		OutputDir:          "screenshots",
		JpegQuality:        50,
		ChangeThreshold:    4.0,
		StitchMonitors:     true,
		ScaleFactor:        1.0,
		IdleTimeoutMinutes: 5,
		RetentionDays:      30,
		ScheduleEnabled:    false,
		ScheduleDays:       []int{1, 2, 3, 4, 5},
		ScheduleFrom:       "08:00",
		ScheduleTo:         "18:00",
	}
}

func LoadConfig(path string) (Config, error) {
	cfg := DefaultConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	return cfg, yaml.Unmarshal(data, &cfg)
}

func SaveConfig(path string, c Config) error {
	data, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}
