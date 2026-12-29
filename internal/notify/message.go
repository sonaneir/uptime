package notify

import (
	"net/url"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
)

// Every channel limits the length of a message and rejects a longer one, so the parts are cut.
const (
	maxNameLength   = 100
	maxReasonLength = 300
	maxTargetLength = 300
)

// Alert is a notification that is ready to be shown. Every channel formats it in its own way.
type Alert struct {
	Down     bool // false when the monitor has recovered
	Name     string
	Reason   string
	Target   string
	Started  time.Time
	Resolved time.Time // zero while the monitor is down
}

func newAlert(n monitor.Notification) Alert {
	a := Alert{
		Down:    true,
		Name:    shorten(n.MonitorName, maxNameLength),
		Reason:  shorten(n.Reason, maxReasonLength),
		Target:  shorten(publicTarget(n.Target), maxTargetLength),
		Started: n.StartedAt.UTC(),
	}

	if n.Event == monitor.EventResolved && n.ResolvedAt != nil {
		a.Down, a.Resolved = false, n.ResolvedAt.UTC()
	}

	return a
}

// Title says what has happened, for example "🔴 Website is down".
func (a Alert) Title() string {
	if a.Down {
		return "🔴 " + a.Name + " is down"
	}

	return "🟢 " + a.Name + " is up again"
}

// Downtime returns the length of the outage after a recovery.
func (a Alert) Downtime() string {
	return monitor.DurationText(a.Resolved.Sub(a.Started))
}

// Period returns when the outage has started, and also its end after a recovery.
func (a Alert) Period() string {
	const day, clock = "2 Jan, 15:04", "15:04"

	switch {
	case a.Down:
		return a.Started.Format(day) + " UTC"
	case a.Started.Format(time.DateOnly) == a.Resolved.Format(time.DateOnly):
		return a.Started.Format(day) + " to " + a.Resolved.Format(clock) + " UTC"
	default:
		return a.Started.Format(day) + " to " + a.Resolved.Format(day) + " UTC"
	}
}

// Text returns the alert without formatting, for clients that cannot show it.
func (a Alert) Text() string {
	text := a.Title()
	if !a.Down {
		text += "\nWas down for: " + a.Downtime()
	}

	return text + "\nReason: " + a.Reason + "\nTime: " + a.Period() + "\nAddress: " + a.Target
}

// publicTarget drops the parts of a URL that can hold a password or a token.
func publicTarget(target string) string {
	u, err := url.Parse(target)
	if err != nil || u.Host == "" {
		return target
	}
	u.User, u.RawQuery, u.Fragment = nil, "", ""

	return u.String()
}

// shorten cuts s to limit characters.
func shorten(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}

	return string(r[:limit-1]) + "…"
}
