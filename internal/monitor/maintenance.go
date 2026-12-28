package monitor

import (
	"errors"
	"time"
)

// MaintenanceWindow is a planned period without alerts. MonitorID is nil when it applies to all monitors.
type MaintenanceWindow struct {
	ID        int64
	MonitorID *int64
	StartsAt  time.Time
	EndsAt    time.Time
	Reason    string
}

// Validate returns an error for the first invalid field.
func (w MaintenanceWindow) Validate() error {
	if w.StartsAt.IsZero() {
		return errors.New("starts_at must be set")
	}

	if w.EndsAt.IsZero() {
		return errors.New("ends_at must be set")
	}

	if !w.StartsAt.Before(w.EndsAt) {
		return errors.New("ends_at must be later than starts_at")
	}

	return nil
}
