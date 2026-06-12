package main

import (
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	IntervalSeconds  int     `yaml:"interval_seconds"`
	OutputDir        string  `yaml:"output_dir"`
	JpegQuality      int     `yaml:"jpeg_quality"`
	Monitors         []int   `yaml:"monitors"`          // leer = alle Monitore
	ChangeThreshold  float64 `yaml:"change_threshold"`  // 0 = immer speichern
	StitchMonitors   bool    `yaml:"stitch_monitors"`   // Monitore zu einer Datei zusammenfuehren
	ScaleFactor      float64 `yaml:"scale_factor"`      // 1.0 = Original, 0.5 = halbe Groesse
}

func DefaultConfig() Config {
	return Config{
		IntervalSeconds: 2,
		OutputDir:       "screenshots",
		JpegQuality:     50,
		ChangeThreshold: 4.0,
		StitchMonitors:  true,
		ScaleFactor:     1.0,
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
