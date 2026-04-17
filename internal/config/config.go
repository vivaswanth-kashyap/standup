// Package config loads the standup configuration file and exposes a
// merged view that callers can layer CLI flags on top of.
package config

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/spf13/viper"
)

const (
	FileName = ".standup.yaml"
)

// Config is the on-disk schema for .standup.yaml.
type Config struct {
	WatchedPaths []string `mapstructure:"watched_paths"`
	Author       string   `mapstructure:"author"`
	Days         int      `mapstructure:"days"`
}

// DefaultPath returns the canonical config file path in the user's home dir.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, FileName), nil
}

// Load reads ~/.standup.yaml if present. A missing file is not an error —
// callers get a zero-value Config and can fall back to their own defaults.
func Load() (Config, error) {
	var cfg Config

	v := viper.New()
	v.SetConfigName(".standup")
	v.SetConfigType("yaml")

	home, err := os.UserHomeDir()
	if err != nil {
		return cfg, err
	}
	v.AddConfigPath(home)

	if err := v.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if errors.As(err, &notFound) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := v.Unmarshal(&cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}
