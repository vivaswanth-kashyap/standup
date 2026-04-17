// Package config loads the standup configuration file and exposes a
// merged view that callers can layer CLI flags on top of.
package config

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
)

const (
	FileName = ".standup.yaml"
)

// Config is the on-disk schema for .standup.yaml.
type Config struct {
	WatchedPaths []string         `mapstructure:"watched_paths" yaml:"watched_paths,omitempty"`
	Author       string           `mapstructure:"author"        yaml:"author,omitempty"`
	Days         int              `mapstructure:"days"          yaml:"days,omitempty"`
	Summarizer   SummarizerConfig `mapstructure:"summarizer"    yaml:"summarizer,omitempty"`
}

// SummarizerConfig controls the optional LLM-backed summary feature.
// Zero value means "disabled" — Build() returns a noop summarizer.
type SummarizerConfig struct {
	Provider            string `mapstructure:"provider"              yaml:"provider,omitempty"`
	Model               string `mapstructure:"model"                 yaml:"model,omitempty"`
	Endpoint            string `mapstructure:"endpoint"              yaml:"endpoint,omitempty"`
	APIKeyEnv           string `mapstructure:"api_key_env"           yaml:"api_key_env,omitempty"`
	IncludeDiffs        bool   `mapstructure:"include_diffs"         yaml:"include_diffs"`
	DiffLineCap         int    `mapstructure:"diff_line_cap"         yaml:"diff_line_cap,omitempty"`
	MaxParallel         int    `mapstructure:"max_parallel"          yaml:"max_parallel,omitempty"`
	TimeoutSeconds      int    `mapstructure:"timeout_seconds"       yaml:"timeout_seconds,omitempty"`
	CloudDiffsConfirmed bool   `mapstructure:"cloud_diffs_confirmed" yaml:"cloud_diffs_confirmed"`
}

// DefaultPath returns the canonical config file path in the user's home dir.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, FileName), nil
}

// Save writes cfg to ~/.standup.yaml with 0o600 permissions. Existing comments
// and field ordering are not preserved — callers should treat Save as authoritative
// (used by `standup init` and by the cloud-diff consent flow).
func Save(cfg Config) error {
	path, err := DefaultPath()
	if err != nil {
		return err
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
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
