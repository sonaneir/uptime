package monitor

import (
	"errors"
	"testing"
	"time"
)

func validMonitor() Monitor {
	return Monitor{
		Name:              "YouTube",
		Type:              TypeHTTP,
		Target:            "https://youtube.com",
		Interval:          60 * time.Second,
		Timeout:           10 * time.Second,
		FailureThreshold:  3,
		RecoveryThreshold: 2,
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		change  func(*Monitor)
		wantErr error
	}{
		{
			name:    "valid monitor",
			change:  func(m *Monitor) {},
			wantErr: nil,
		},
		{
			name:    "invalid type field",
			change:  func(m *Monitor) { m.Type = "" },
			wantErr: ErrUnknownType,
		},
		{
			name:    "timeout is longer than the interval",
			change:  func(m *Monitor) { m.Timeout = 90 * time.Second },
			wantErr: ErrTimeoutTooLong,
		},
		{
			name:    "timeout is equal to the interval",
			change:  func(m *Monitor) { m.Timeout = m.Interval },
			wantErr: ErrTimeoutTooLong,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := validMonitor()
			tt.change(&m)

			err := m.Validate()
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Validate() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateRejectsInvalidFields(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Monitor)
	}{
		{
			name:   "invalid name field",
			change: func(m *Monitor) { m.Name = "" },
		},
		{
			name:   "invalid target field",
			change: func(m *Monitor) { m.Target = "" },
		},
		{
			name:   "invalid interval field",
			change: func(m *Monitor) { m.Interval = 0 },
		},
		{
			name:   "invalid timeout field",
			change: func(m *Monitor) { m.Timeout = 0 },
		},
		{
			name:   "invalid failure threshold field",
			change: func(m *Monitor) { m.FailureThreshold = 0 },
		},
		{
			name:   "invalid recovery threshold field",
			change: func(m *Monitor) { m.RecoveryThreshold = 0 },
		},
		{
			name:   "negative certificate expiry days",
			change: func(m *Monitor) { m.CertExpiryDays = -1 },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := validMonitor()
			tt.change(&m)

			if err := m.Validate(); err == nil {
				t.Error("Validate() error = nil, want an error")
			}
		})
	}
}
