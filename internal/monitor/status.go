package monitor

import (
	"math"
	"time"
)

// State is what visitors see about a monitor right now.
type State string

// States of a monitor.
const (
	StateUp          State = "up"
	StateDown        State = "down"
	StateMaintenance State = "maintenance"
	StateUnknown     State = "unknown" // there were no checks yet
)

// Status is the public view of a monitor. It holds no target and no error text.
type Status struct {
	ID    int64
	Name  string
	State State
	Since time.Time // start of the outage when the state is down
	Until time.Time // end of the planned work when the state is maintenance
	Days  []Day     // from old to new, a day without checks is included too
}

// Day counts the checks of one UTC day. Checks during maintenance are left out.
type Day struct {
	Date       time.Time
	Checks     int
	Successful int
}

// Uptime returns the percentage of successful checks, or false when there were none.
// It is rounded down, so 100 means that there were no failures at all.
func (d Day) Uptime() (float64, bool) {
	if d.Checks == 0 {
		return 0, false
	}

	return math.Floor(float64(d.Successful)*10000/float64(d.Checks)) / 100, true
}

// Total adds up all days.
func (s Status) Total() Day {
	var total Day
	for _, d := range s.Days {
		total.Checks += d.Checks
		total.Successful += d.Successful
	}

	return total
}
