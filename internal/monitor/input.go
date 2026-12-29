package monitor

import (
	"cmp"
	"errors"
	"fmt"
	"time"
)

// Values for the fields that an Input does not set.
const (
	defaultInterval          = "60s"
	defaultTimeout           = "10s"
	defaultFailureThreshold  = 3
	defaultRecoveryThreshold = 2
)

// Input is a monitor as people write it: in the monitors file and in API requests.
// Durations are strings, so a number without a unit is an error and not nanoseconds.
type Input struct {
	Name              string `json:"name" mapstructure:"name"`
	Type              string `json:"type" mapstructure:"type"`
	Target            string `json:"target" mapstructure:"target"`
	Interval          string `json:"interval,omitempty" mapstructure:"interval"`
	Timeout           string `json:"timeout,omitempty" mapstructure:"timeout"`
	FailureThreshold  int    `json:"failure_threshold,omitempty" mapstructure:"failure_threshold"`
	RecoveryThreshold int    `json:"recovery_threshold,omitempty" mapstructure:"recovery_threshold"`
	ExpectedStatus    int    `json:"expected_status,omitempty" mapstructure:"expected_status"`
	CertExpiryDays    int    `json:"cert_expiry_days,omitempty" mapstructure:"cert_expiry_days"`
	Enabled           *bool  `json:"enabled,omitempty" mapstructure:"enabled"` // nil means true
}

// NewInput is the reverse of Input.Monitor.
func NewInput(m Monitor) Input {
	return Input{
		Name:              m.Name,
		Type:              string(m.Type),
		Target:            m.Target,
		Interval:          m.Interval.String(),
		Timeout:           m.Timeout.String(),
		FailureThreshold:  m.FailureThreshold,
		RecoveryThreshold: m.RecoveryThreshold,
		ExpectedStatus:    m.ExpectedStatus,
		CertExpiryDays:    m.CertExpiryDays,
		Enabled:           &m.Enabled,
	}
}

// Monitor fills in the defaults and validates the result.
func (in Input) Monitor() (Monitor, error) {
	interval, err := time.ParseDuration(cmp.Or(in.Interval, defaultInterval))
	if err != nil {
		return Monitor{}, &FieldError{"interval", fmt.Errorf("interval: %w", err)}
	}

	timeout, err := time.ParseDuration(cmp.Or(in.Timeout, defaultTimeout))
	if err != nil {
		return Monitor{}, &FieldError{"timeout", fmt.Errorf("timeout: %w", err)}
	}

	m := Monitor{
		Name:              in.Name,
		Type:              Type(in.Type),
		Target:            in.Target,
		Interval:          interval,
		Timeout:           timeout,
		FailureThreshold:  cmp.Or(in.FailureThreshold, defaultFailureThreshold),
		RecoveryThreshold: cmp.Or(in.RecoveryThreshold, defaultRecoveryThreshold),
		ExpectedStatus:    in.ExpectedStatus,
		CertExpiryDays:    in.CertExpiryDays,
		Enabled:           in.Enabled == nil || *in.Enabled,
	}

	return m, m.Validate()
}

// FromInputs converts a whole list and checks that names do not repeat.
func FromInputs(inputs []Input) ([]Monitor, error) {
	// An empty list would disable every monitor, which is more likely a mistake.
	if len(inputs) == 0 {
		return nil, errors.New("no monitors")
	}

	monitors := make([]Monitor, 0, len(inputs))
	seen := make(map[string]bool, len(inputs))

	for i, in := range inputs {
		m, err := in.Monitor()
		if err != nil {
			return nil, fmt.Errorf("monitor #%d %q: %w", i+1, in.Name, err)
		}

		if seen[m.Name] {
			return nil, fmt.Errorf("monitor #%d %q: name is already used", i+1, in.Name)
		}
		seen[m.Name] = true

		monitors = append(monitors, m)
	}

	return monitors, nil
}
