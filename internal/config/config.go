package config

import (
	"errors"
	"fmt"
	"net/url"

	"github.com/spf13/viper"

	"github.com/sonaneir/uptime/internal/auth"
)

// Config holds the service settings.
type Config struct {
	DatabaseURL string `mapstructure:"database_url"`
	HTTPAddr    string `mapstructure:"http_addr"`
	Workers     int    `mapstructure:"workers"`

	// MetricsAddr is the private address of the metrics and profiles. They are off without it.
	MetricsAddr string `mapstructure:"metrics_addr"`

	// TracesURL is where traces go, for example http://localhost:4318. Tracing is off without it.
	// TracesShare is the part of the checks that is recorded, from 0 to 1.
	TracesURL   string  `mapstructure:"traces_url"`
	TracesShare float64 `mapstructure:"traces_share"`

	// AdminPasswordHash comes from the command "uptime password". Without it the admin pages are off.
	AdminPasswordHash string `mapstructure:"admin_password_hash"`

	// GitHub is one more way to sign in to the admin pages, only for the account with this ID.
	GitHubClientID     string `mapstructure:"github_client_id"`
	GitHubClientSecret string `mapstructure:"github_client_secret"`
	GitHubUserID       int64  `mapstructure:"github_user_id"`

	// A channel without settings is turned off.
	TelegramToken  string `mapstructure:"telegram_token"`
	TelegramChatID string `mapstructure:"telegram_chat_id"`

	SlackWebhookURL string `mapstructure:"slack_webhook_url"`

	SMTPAddr     string `mapstructure:"smtp_addr"`
	SMTPUsername string `mapstructure:"smtp_username"`
	SMTPPassword string `mapstructure:"smtp_password"`
	EmailFrom    string `mapstructure:"email_from"`
	EmailTo      string `mapstructure:"email_to"`
}

// Load reads settings from environment variables with the UPTIME_ prefix.
func Load() (Config, error) {
	v := viper.New()
	v.SetEnvPrefix("uptime")
	v.AutomaticEnv()

	// Viper looks up a variable only when it knows the key, so every key needs a default.
	v.SetDefault("database_url", "")
	v.SetDefault("http_addr", ":8080")
	v.SetDefault("workers", 10)
	v.SetDefault("metrics_addr", "")
	v.SetDefault("traces_url", "")
	v.SetDefault("traces_share", 1)
	v.SetDefault("admin_password_hash", "")
	v.SetDefault("github_client_id", "")
	v.SetDefault("github_client_secret", "")
	v.SetDefault("github_user_id", 0)
	v.SetDefault("telegram_token", "")
	v.SetDefault("telegram_chat_id", "")
	v.SetDefault("slack_webhook_url", "")
	v.SetDefault("smtp_addr", "")
	v.SetDefault("smtp_username", "")
	v.SetDefault("smtp_password", "")
	v.SetDefault("email_from", "")
	v.SetDefault("email_to", "")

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

	if cfg.TracesURL != "" && !isWebURL(cfg.TracesURL) {
		return Config{}, fmt.Errorf("UPTIME_TRACES_URL must be a full URL such as http://localhost:4318, got %q", cfg.TracesURL)
	}

	if !(cfg.TracesShare >= 0 && cfg.TracesShare <= 1) {
		return Config{}, fmt.Errorf("UPTIME_TRACES_SHARE must be from 0 to 1, got %g", cfg.TracesShare)
	}

	if cfg.AdminPasswordHash != "" && !auth.IsPasswordHash(cfg.AdminPasswordHash) {
		return Config{}, errors.New("UPTIME_ADMIN_PASSWORD_HASH must be the output of \"uptime password\", in single quotes")
	}

	if (cfg.GitHubClientID == "") != (cfg.GitHubClientSecret == "") || (cfg.GitHubClientID == "") != (cfg.GitHubUserID == 0) {
		return Config{}, errors.New("UPTIME_GITHUB_CLIENT_ID, UPTIME_GITHUB_CLIENT_SECRET and UPTIME_GITHUB_USER_ID must be set together")
	}

	if cfg.GitHubClientID != "" && cfg.AdminPasswordHash == "" {
		return Config{}, errors.New("the sign-in with GitHub needs UPTIME_ADMIN_PASSWORD_HASH too")
	}

	if (cfg.TelegramToken == "") != (cfg.TelegramChatID == "") {
		return Config{}, errors.New("UPTIME_TELEGRAM_TOKEN and UPTIME_TELEGRAM_CHAT_ID must be set together")
	}

	// The URL is a secret, so the error must not contain it.
	if cfg.SlackWebhookURL != "" && !isWebURL(cfg.SlackWebhookURL) {
		return Config{}, errors.New("UPTIME_SLACK_WEBHOOK_URL must be a full URL that starts with https://")
	}

	if (cfg.SMTPAddr == "") != (cfg.EmailFrom == "") || (cfg.SMTPAddr == "") != (cfg.EmailTo == "") {
		return Config{}, errors.New("UPTIME_SMTP_ADDR, UPTIME_EMAIL_FROM and UPTIME_EMAIL_TO must be set together")
	}

	if (cfg.SMTPUsername == "") != (cfg.SMTPPassword == "") {
		return Config{}, errors.New("UPTIME_SMTP_USERNAME and UPTIME_SMTP_PASSWORD must be set together")
	}

	return cfg, nil
}

func isWebURL(s string) bool {
	u, err := url.Parse(s)

	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}
