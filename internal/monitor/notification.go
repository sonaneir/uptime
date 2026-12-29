package monitor

import "time"

// Event is what happened to an incident.
type Event string

// Incident events that the owner is notified about.
const (
	EventOpened   Event = "opened"
	EventResolved Event = "resolved"
)

// Channel is a way to reach the owner.
type Channel string

// Channels that alerts can be sent to.
const (
	ChannelTelegram Channel = "telegram"
	ChannelSlack    Channel = "slack"
	ChannelEmail    Channel = "email"
)

// Notification is a message about an incident that one channel has not delivered yet.
type Notification struct {
	ID          int64
	Event       Event
	MonitorName string
	Target      string
	Reason      string
	StartedAt   time.Time
	ResolvedAt  *time.Time // nil while the incident is open
	Attempts    int        // failed deliveries so far
}
