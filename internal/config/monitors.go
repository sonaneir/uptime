package config

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/viper"

	"github.com/sonaneir/uptime/internal/monitor"
)

// LoadMonitors reads and validates the monitors file.
func LoadMonitors(path string) ([]monitor.Monitor, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("read monitors file: %w", err)
	}
	defer func() { _ = file.Close() }()

	monitors, err := ReadMonitors(file)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	return monitors, nil
}

// ReadMonitors is LoadMonitors for a file that is already open.
func ReadMonitors(r io.Reader) ([]monitor.Monitor, error) {
	v := viper.New()
	v.SetConfigType("yaml")

	if err := v.ReadConfig(r); err != nil {
		return nil, fmt.Errorf("read monitors file: %w", err)
	}

	var file struct {
		Monitors []monitor.Input `mapstructure:"monitors"`
	}

	// UnmarshalExact rejects unknown fields, so a typo does not silently become a default.
	if err := v.UnmarshalExact(&file); err != nil {
		return nil, fmt.Errorf("parse monitors: %w", err)
	}

	return monitor.FromInputs(file.Monitors)
}
