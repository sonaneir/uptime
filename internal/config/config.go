package config

import (
	"errors"
	"fmt"

	"github.com/spf13/viper"
)

// Config holds the service settings.
type Config struct {
	DatabaseURL  string `mapstructure:"database_url"`
	MonitorsFile string `mapstructure:"monitors_file"`
	HTTPAddr     string `mapstructure:"http_addr"`
	Workers      int    `mapstructure:"workers"`
}

// Load reads settings from environment variables with the UPTIME_ prefix.
func Load() (Config, error) {
	v := viper.New()
	v.SetEnvPrefix("uptime")
	v.AutomaticEnv()

	// Viper looks up a variable only when it knows the key, so every key needs a default.
	v.SetDefault("database_url", "")
	v.SetDefault("monitors_file", "monitors.yaml")
	v.SetDefault("http_addr", ":8080")
	v.SetDefault("workers", 10)

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return Config{}, fmt.Errorf("read settings: %w", err)
	}

	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("UPTIME_DATABASE_URL must be set")
	}

	if cfg.Workers < 1 {
		return Config{}, fmt.Errorf("UPTIME_WORKERS must be at least 1, got %d", cfg.Workers)
	}

	return cfg, nil
}
