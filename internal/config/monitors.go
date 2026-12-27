package config

import (
	"cmp"
	"fmt"
	"time"

	"github.com/spf13/viper"

	"github.com/sonaneir/uptime/internal/monitor"
)

// Values for the fields that a monitor in the file does not set.
const (
	defaultInterval          = "60s"
	defaultTimeout           = "10s"
	defaultFailureThreshold  = 3
	defaultRecoveryThreshold = 2
)

// monitorEntry is one monitor as it is written in the file.
// Durations are strings, so a number without a unit is an error and not nanoseconds.
type monitorEntry struct {
	Name              string `mapstructure:"name"`
	Type              string `mapstructure:"type"`
	Target            string `mapstructure:"target"`
	Interval          string `mapstructure:"interval"`
	Timeout           string `mapstructure:"timeout"`
	FailureThreshold  int    `mapstructure:"failure_threshold"`
	RecoveryThreshold int    `mapstructure:"recovery_threshold"`
	ExpectedStatus    int    `mapstructure:"expected_status"`
	CertExpiryDays    int    `mapstructure:"cert_expiry_days"`
}

// LoadMonitors reads and validates the monitors file.
func LoadMonitors(path string) ([]monitor.Monitor, error) {
	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("yaml")

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("read monitors file: %w", err)
	}

	var file struct {
		Monitors []monitorEntry `mapstructure:"monitors"`
	}

	// UnmarshalExact rejects unknown fields, so a typo does not silently become a default.
	if err := v.UnmarshalExact(&file); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}

	// An empty list would disable every monitor, which is more likely a mistake.
	if len(file.Monitors) == 0 {
		return nil, fmt.Errorf("%s: no monitors", path)
	}

	monitors := make([]monitor.Monitor, 0, len(file.Monitors))
	seen := make(map[string]bool, len(file.Monitors))

	for i, entry := range file.Monitors {
		m, err := entry.toMonitor()
		if err != nil {
			return nil, fmt.Errorf("%s: monitor #%d %q: %w", path, i+1, entry.Name, err)
		}

		if seen[m.Name] {
			return nil, fmt.Errorf("%s: monitor #%d %q: name is already used", path, i+1, entry.Name)
		}
		seen[m.Name] = true

		monitors = append(monitors, m)
	}

	return monitors, nil
}

func (e monitorEntry) toMonitor() (monitor.Monitor, error) {
	interval, err := time.ParseDuration(cmp.Or(e.Interval, defaultInterval))
	if err != nil {
		return monitor.Monitor{}, fmt.Errorf("interval: %w", err)
	}

	timeout, err := time.ParseDuration(cmp.Or(e.Timeout, defaultTimeout))
	if err != nil {
		return monitor.Monitor{}, fmt.Errorf("timeout: %w", err)
	}

	m := monitor.Monitor{
		Name:              e.Name,
		Type:              monitor.Type(e.Type),
		Target:            e.Target,
		Interval:          interval,
		Timeout:           timeout,
		FailureThreshold:  cmp.Or(e.FailureThreshold, defaultFailureThreshold),
		RecoveryThreshold: cmp.Or(e.RecoveryThreshold, defaultRecoveryThreshold),
		ExpectedStatus:    e.ExpectedStatus,
		CertExpiryDays:    e.CertExpiryDays,
	}

	return m, m.Validate()
}
