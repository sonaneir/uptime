package monitor

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDayUptime(t *testing.T) {
	tests := []struct {
		name               string
		checks, successful int
		want               float64
		ok                 bool
	}{
		{"no checks", 0, 0, 0, false},
		{"all failed", 10, 0, 0, true},
		{"all successful", 1440, 1440, 100, true},
		{"one failure is never 100", 100000, 99999, 99.99, true},
		{"rounded down", 3, 2, 66.66, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Day{Checks: tt.checks, Successful: tt.successful}.Uptime()
			assert.Equal(t, tt.ok, ok)
			assert.InDelta(t, tt.want, got, 1e-9)
		})
	}
}

func TestStatusTotal(t *testing.T) {
	s := Status{Days: []Day{{Checks: 2, Successful: 1}, {}, {Checks: 3, Successful: 3}}}
	assert.Equal(t, Day{Checks: 5, Successful: 4}, s.Total())
}
