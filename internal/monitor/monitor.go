package monitor

import (
	"errors"
	"fmt"
	"time"
)

var (
	ErrUnknownType    = errors.New("unknown monitor type")
	ErrTimeoutTooLong = errors.New("timeout must be shorter than interval")
)

type Type string

const (
	TypeHTTP Type = "http"
	TypeTCP  Type = "tcp"
	TypeDNS  Type = "dns"
	TypeTLS  Type = "tls"
)

type Monitor struct {
	ID                int64
	Name              string
	Type              Type
	Target            string
	Interval          time.Duration
	Timeout           time.Duration
	FailureThreshold  int
	RecoveryThreshold int
	ExpectedStatus    int
}

type CheckResult struct {
	MonitorID int64
	CheckedAt time.Time
	Duration  time.Duration
	Success   bool
	Reason    string
}

func (m Monitor) Validate() error {
	if m.Name == "" {
		return errors.New("empty name field")
	}

	if m.Target == "" {
		return errors.New("empty target field")
	}

	switch m.Type {
	case TypeHTTP, TypeTCP, TypeDNS, TypeTLS:
	default:
		return fmt.Errorf("type %q: %w", m.Type, ErrUnknownType)
	}

	if m.Interval <= 0 {
		return errors.New("interval must be positive")
	}

	if m.Timeout <= 0 {
		return errors.New("timeout must be positive")
	}

	if m.Timeout >= m.Interval {
		return fmt.Errorf("timeout %s, interval %s: %w", m.Timeout, m.Interval, ErrTimeoutTooLong)
	}

	if m.FailureThreshold < 1 {
		return errors.New("failure threshold must be at least 1")
	}

	if m.RecoveryThreshold < 1 {
		return errors.New("recovery threshold must be at least 1")
	}

	return nil
}
