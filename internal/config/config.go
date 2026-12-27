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

	// Both are empty when alerts are turned off.
	TelegramToken  string `mapstructure:"telegram_token"`
	TelegramChatID string `mapstructure:"telegram_chat_id"`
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
	v.SetDefault("telegram_token", "")
	v.SetDefault("telegram_chat_id", "")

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

	if (cfg.TelegramToken == "") != (cfg.TelegramChatID == "") {
		return Config{}, errors.New("UPTIME_TELEGRAM_TOKEN and UPTIME_TELEGRAM_CHAT_ID must be set together")
	}

	return cfg, nil
}
