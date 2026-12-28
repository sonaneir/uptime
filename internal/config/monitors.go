package config

import (
	"fmt"

	"github.com/spf13/viper"

	"github.com/sonaneir/uptime/internal/monitor"
)

// LoadMonitors reads and validates the monitors file.
func LoadMonitors(path string) ([]monitor.Monitor, error) {
	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("yaml")

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("read monitors file: %w", err)
	}

	var file struct {
		Monitors []monitor.Input `mapstructure:"monitors"`
	}

	// UnmarshalExact rejects unknown fields, so a typo does not silently become a default.
	if err := v.UnmarshalExact(&file); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}

	monitors, err := monitor.FromInputs(file.Monitors)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	return monitors, nil
}
