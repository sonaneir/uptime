package monitor

import (
	"testing"
	"time"
)

func TestMaintenanceWindowValidate(t *testing.T) {
	start := time.Date(2026, 12, 29, 2, 0, 0, 0, time.UTC)

	tests := []struct {
		name             string
		startsAt, endsAt time.Time
		wantErr          bool
	}{
		{"valid", start, start.Add(time.Hour), false},
		{"no start", time.Time{}, start.Add(time.Hour), true},
		{"no end", start, time.Time{}, true},
		{"end before start", start, start.Add(-time.Hour), true},
		{"end equals start", start, start, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := MaintenanceWindow{StartsAt: tt.startsAt, EndsAt: tt.endsAt}
			err := w.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
