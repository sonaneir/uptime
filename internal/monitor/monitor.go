package monitor

import (
	"errors"
	"fmt"
	"time"
)

// Validation errors that callers can tell apart with errors.Is.
var (
	ErrUnknownType    = errors.New("unknown monitor type")
	ErrTimeoutTooLong = errors.New("timeout must be shorter than interval")
)

// Type is the kind of check a monitor runs.
type Type string

// Supported monitor types.
const (
	TypeHTTP Type = "http"
	TypeTCP  Type = "tcp"
	TypeDNS  Type = "dns"
	TypeTLS  Type = "tls"
)

// Monitor describes one target and how to check it.
type Monitor struct {
	ID                int64
	Name              string
	Type              Type
	Target            string
	Interval          time.Duration
	Timeout           time.Duration
	FailureThreshold  int
	RecoveryThreshold int
	ExpectedStatus    int // HTTP only; 0 means 200
	CertExpiryDays    int // TLS only: fail when fewer days are left; 0 means 14
	Enabled           bool
}

// CheckResult is the outcome of one check. Reason is empty on success.
type CheckResult struct {
	MonitorID int64
	CheckedAt time.Time
	Duration  time.Duration
	Success   bool
	Reason    string

	// TraceParent links the handling of the result to the trace of the check. It is empty without tracing.
	TraceParent string
}

// Check is a saved result of a check.
type Check struct {
	ID int64
	CheckResult
}

// Incident is a period when a monitor was down. ResolvedAt is nil while it is open.
type Incident struct {
	ID         int64
	MonitorID  int64
	Reason     string
	StartedAt  time.Time
	ResolvedAt *time.Time
}

// FieldError tells which field is wrong. Field has the name from the monitors file.
type FieldError struct {
	Field string
	Err   error
}

func (e *FieldError) Error() string { return e.Err.Error() }

func (e *FieldError) Unwrap() error { return e.Err }

// Validate returns a FieldError for the first invalid field.
func (m Monitor) Validate() error {
	if m.Name == "" {
		return &FieldError{"name", errors.New("name must not be empty")}
	}

	if m.Target == "" {
		return &FieldError{"target", errors.New("target must not be empty")}
	}

	switch m.Type {
	case TypeHTTP, TypeTCP, TypeDNS, TypeTLS:
	default:
		return &FieldError{"type", fmt.Errorf("type %q: %w", m.Type, ErrUnknownType)}
	}

	if err := validateTarget(m.Type, m.Target); err != nil {
		return &FieldError{"target", fmt.Errorf("target %q: %w", m.Target, err)}
	}

	if m.Interval <= 0 {
		return &FieldError{"interval", errors.New("interval must be positive")}
	}

	if m.Timeout <= 0 {
		return &FieldError{"timeout", errors.New("timeout must be positive")}
	}

	if m.Timeout >= m.Interval {
		return &FieldError{"timeout", fmt.Errorf("timeout %s, interval %s: %w", m.Timeout, m.Interval, ErrTimeoutTooLong)}
	}

	if m.FailureThreshold < 1 {
		return &FieldError{"failure_threshold", errors.New("failure threshold must be at least 1")}
	}

	if m.RecoveryThreshold < 1 {
		return &FieldError{"recovery_threshold", errors.New("recovery threshold must be at least 1")}
	}

	if m.CertExpiryDays < 0 {
		return &FieldError{"cert_expiry_days", errors.New("certificate expiry days must not be negative")}
	}

	return nil
}
