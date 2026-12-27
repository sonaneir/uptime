package incident

import (
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
)

// state tracks how close a monitor is to opening or resolving an incident.
type state struct {
	monitor monitor.Monitor
	down    bool      // an incident is open
	streak  int       // results in a row that contradict down
	since   time.Time // when the streak started
}

// add counts one result and reports whether the state has to change.
// While the monitor is up only failures count, while it is down only successes do.
func (s *state) add(r monitor.CheckResult) bool {
	if r.Success != s.down {
		s.streak = 0
		return false
	}

	if s.streak == 0 {
		s.since = r.CheckedAt
	}
	s.streak++

	return s.streak >= s.threshold()
}

// threshold returns how many results in a row change the state.
func (s *state) threshold() int {
	if s.down {
		return s.monitor.RecoveryThreshold
	}

	return s.monitor.FailureThreshold
}

// set records that the incident was opened or resolved.
func (s *state) set(down bool) {
	s.down = down
	s.streak = 0
}
