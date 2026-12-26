package monitor

import "time"

// Event is what happened to an incident.
type Event string

// Incident events that the owner is notified about.
const (
	EventOpened   Event = "opened"
	EventResolved Event = "resolved"
)

// Notification is a message about an incident that has not been delivered yet.
type Notification struct {
	ID          int64
	Event       Event
	MonitorName string
	Reason      string
	StartedAt   time.Time
	ResolvedAt  *time.Time // nil while the incident is open
	Attempts    int        // failed deliveries so far
}
