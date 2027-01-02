package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sonaneir/uptime/internal/monitor"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("UPTIME_DATABASE_URL", "postgres://localhost/uptime")

	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, Config{
		DatabaseURL: "postgres://localhost/uptime",
		HTTPAddr:    ":8080",
		Workers:     10,
		TracesShare: 1,
	}, cfg)
}

func TestLoadOverrides(t *testing.T) {
	t.Setenv("UPTIME_DATABASE_URL", "postgres://localhost/uptime")
	t.Setenv("UPTIME_HTTP_ADDR", ":9000")
	t.Setenv("UPTIME_WORKERS", "25")
	t.Setenv("UPTIME_TELEGRAM_TOKEN", "123:abc")
	t.Setenv("UPTIME_TELEGRAM_CHAT_ID", "-42")
	t.Setenv("UPTIME_SLACK_WEBHOOK_URL", "https://hooks.slack.com/services/T/B/X")
	t.Setenv("UPTIME_SMTP_ADDR", "smtp.example.com:587")
	t.Setenv("UPTIME_SMTP_USERNAME", "user")
	t.Setenv("UPTIME_SMTP_PASSWORD", "password")
	t.Setenv("UPTIME_EMAIL_FROM", "uptime@example.com")
	t.Setenv("UPTIME_EMAIL_TO", "me@example.com")

	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, Config{
		DatabaseURL: "postgres://localhost/uptime",
		HTTPAddr:    ":9000",
		Workers:     25,
		TracesShare: 1,

		TelegramToken:  "123:abc",
		TelegramChatID: "-42",

		SlackWebhookURL: "https://hooks.slack.com/services/T/B/X",

		SMTPAddr:     "smtp.example.com:587",
		SMTPUsername: "user",
		SMTPPassword: "password",
		EmailFrom:    "uptime@example.com",
		EmailTo:      "me@example.com",
	}, cfg)
}

func TestLoadInvalid(t *testing.T) {
	tests := []struct {
		name, databaseURL, workers, wantErr string
	}{
		{"no database", "", "10", "UPTIME_DATABASE_URL"},
		{"no workers", "postgres://localhost/uptime", "0", "UPTIME_WORKERS"},
		{"workers is not a number", "postgres://localhost/uptime", "many", "workers"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("UPTIME_DATABASE_URL", tt.databaseURL)
			t.Setenv("UPTIME_WORKERS", tt.workers)

			_, err := Load()
			require.ErrorContains(t, err, tt.wantErr)
			t.Log(err)
		})
	}
}

func TestLoadTelegramWithoutChat(t *testing.T) {
	t.Setenv("UPTIME_DATABASE_URL", "postgres://localhost/uptime")
	t.Setenv("UPTIME_TELEGRAM_TOKEN", "123:abc")

	_, err := Load()
	require.ErrorContains(t, err, "UPTIME_TELEGRAM_CHAT_ID")
	assert.NotContains(t, err.Error(), "123:abc")
}

func TestLoadSlackURL(t *testing.T) {
	t.Setenv("UPTIME_DATABASE_URL", "postgres://localhost/uptime")

	for _, address := range []string{"hooks.slack.com/SECRET", "/SECRET", "https://SECRET\n", "ftp://slack.com/SECRET"} {
		t.Setenv("UPTIME_SLACK_WEBHOOK_URL", address)

		_, err := Load()
		require.ErrorContains(t, err, "UPTIME_SLACK_WEBHOOK_URL", address)
		assert.NotContains(t, err.Error(), "SECRET")
	}
}

func TestLoadEmailIncomplete(t *testing.T) {
	complete := map[string]string{
		"UPTIME_DATABASE_URL":  "postgres://localhost/uptime",
		"UPTIME_SMTP_ADDR":     "smtp.example.com:587",
		"UPTIME_SMTP_USERNAME": "user",
		"UPTIME_SMTP_PASSWORD": "SECRET",
		"UPTIME_EMAIL_FROM":    "uptime@example.com",
		"UPTIME_EMAIL_TO":      "me@example.com",
	}

	for _, missing := range []string{
		"UPTIME_SMTP_ADDR", "UPTIME_SMTP_USERNAME", "UPTIME_SMTP_PASSWORD", "UPTIME_EMAIL_FROM", "UPTIME_EMAIL_TO",
	} {
		t.Run(missing, func(t *testing.T) {
			for key, value := range complete {
				t.Setenv(key, value)
			}
			t.Setenv(missing, "")

			_, err := Load()
			require.ErrorContains(t, err, missing)
			assert.NotContains(t, err.Error(), "SECRET")
		})
	}
}

func TestLoadMonitors(t *testing.T) {
	monitors, err := LoadMonitors("../../monitors.example.yaml")
	require.NoError(t, err)
	require.Len(t, monitors, 4)

	assert.Equal(t, monitor.Monitor{
		Name:              "Website",
		Type:              monitor.TypeHTTP,
		Target:            "https://example.com",
		Interval:          time.Minute,
		Timeout:           10 * time.Second,
		FailureThreshold:  3,
		RecoveryThreshold: 2,
		Enabled:           true,
	}, monitors[0], "omitted fields must get defaults")

	assert.Equal(t, monitor.Monitor{
		Name:              "Certificate",
		Type:              monitor.TypeTLS,
		Target:            "example.com:443",
		Interval:          12 * time.Hour,
		Timeout:           5 * time.Second,
		FailureThreshold:  1,
		RecoveryThreshold: 1,
		CertExpiryDays:    21,
		Enabled:           true,
	}, monitors[3])
}

func TestLoadMonitorsInvalid(t *testing.T) {
	const site = "monitors:\n  - {name: Site, type: http, target: 'https://example.com'"

	tests := []struct {
		name, content string
		wantErr       []string
	}{
		{"broken YAML", "monitors: [", []string{"read monitors file"}},
		{"empty list", "monitors: []", []string{"no monitors"}},
		{"unknown field", site + ", intervall: 30s}", []string{"monitors[0]", "intervall"}},
		{"interval without a unit", site + ", interval: 60}", []string{`"Site"`, "interval", "missing unit"}},
		{"invalid target", "monitors:\n  - {name: DB, type: tcp, target: db}", []string{`"DB"`, "target"}},
		{"no name", "monitors:\n  - {type: dns, target: example.com}", []string{"#1", "name"}},
		{"duplicate name", site + "}\n  - {name: Site, type: dns, target: example.com}", []string{"#2", `"Site"`, "name"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "monitors.yaml")
			require.NoError(t, os.WriteFile(path, []byte(tt.content), 0o600))

			_, err := LoadMonitors(path)
			for _, want := range tt.wantErr {
				require.ErrorContains(t, err, want)
			}
			t.Log(err)
		})
	}
}

func TestLoadMonitorsNoFile(t *testing.T) {
	_, err := LoadMonitors(filepath.Join(t.TempDir(), "monitors.yaml"))
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestLoadAdminPasswordHash(t *testing.T) {
	const hash = "$2a$12$abcdefghijklmnopqrstuuABCDEFGHIJKLMNOPQRSTUVWXYZ01234"
	t.Setenv("UPTIME_DATABASE_URL", "postgres://localhost/uptime")

	t.Setenv("UPTIME_ADMIN_PASSWORD_HASH", hash)
	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, hash, cfg.AdminPasswordHash)

	t.Setenv("UPTIME_ADMIN_PASSWORD_HASH", "SECRET")
	_, err = Load()
	require.ErrorContains(t, err, "UPTIME_ADMIN_PASSWORD_HASH")
	assert.NotContains(t, err.Error(), "SECRET")
}

func TestLoadGitHub(t *testing.T) {
	complete := map[string]string{
		"UPTIME_DATABASE_URL":         "postgres://localhost/uptime",
		"UPTIME_ADMIN_PASSWORD_HASH":  "$2a$12$abcdefghijklmnopqrstuuABCDEFGHIJKLMNOPQRSTUVWXYZ01234",
		"UPTIME_GITHUB_CLIENT_ID":     "id",
		"UPTIME_GITHUB_CLIENT_SECRET": "hidden",
		"UPTIME_GITHUB_USER_ID":       "42",
	}
	for key, value := range complete {
		t.Setenv(key, value)
	}

	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, "id", cfg.GitHubClientID)
	assert.Equal(t, "hidden", cfg.GitHubClientSecret)
	assert.Equal(t, int64(42), cfg.GitHubUserID)

	for _, missing := range []string{
		"UPTIME_ADMIN_PASSWORD_HASH", "UPTIME_GITHUB_CLIENT_ID", "UPTIME_GITHUB_CLIENT_SECRET", "UPTIME_GITHUB_USER_ID",
	} {
		t.Setenv(missing, "")
		_, err := Load()
		require.ErrorContains(t, err, missing)
		assert.NotContains(t, err.Error(), "hidden")
		t.Setenv(missing, complete[missing])
	}
}

func TestLoadMetricsAddr(t *testing.T) {
	t.Setenv("UPTIME_DATABASE_URL", "postgres://localhost/uptime")

	cfg, err := Load()
	require.NoError(t, err)
	assert.Empty(t, cfg.MetricsAddr, "the port must be off by default")

	t.Setenv("UPTIME_METRICS_ADDR", "127.0.0.1:9091")
	cfg, err = Load()
	require.NoError(t, err)
	assert.Equal(t, "127.0.0.1:9091", cfg.MetricsAddr)
}

func TestLoadTraces(t *testing.T) {
	t.Setenv("UPTIME_DATABASE_URL", "postgres://localhost/uptime")
	t.Setenv("UPTIME_TRACES_URL", "http://localhost:4318")
	t.Setenv("UPTIME_TRACES_SHARE", "0.1")

	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, "http://localhost:4318", cfg.TracesURL)
	assert.InDelta(t, 0.1, cfg.TracesShare, 1e-9)

	for _, share := range []string{"-0.1", "1.1", "NaN"} {
		t.Setenv("UPTIME_TRACES_SHARE", share)
		_, err = Load()
		require.ErrorContains(t, err, "UPTIME_TRACES_SHARE", share)
	}

	t.Setenv("UPTIME_TRACES_SHARE", "1")
	t.Setenv("UPTIME_TRACES_URL", "localhost:4318")
	_, err = Load()
	require.ErrorContains(t, err, "UPTIME_TRACES_URL")
}
