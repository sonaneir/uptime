package monitor

import "time"

// ResponsePeriod sums up the checks of a monitor in a short period of time.
type ResponsePeriod struct {
	Start   time.Time
	Checks  int
	Failed  int
	Average time.Duration // of the successful checks
}
