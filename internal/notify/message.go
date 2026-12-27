package notify

import (
	"fmt"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
)

const timeFormat = "2006-01-02 15:04:05 UTC"

// message returns the text of an alert.
func message(n monitor.Notification) string {
	started := n.StartedAt.UTC().Format(timeFormat)

	if n.Event == monitor.EventResolved && n.ResolvedAt != nil {
		return fmt.Sprintf("🟢 UP: %s\nDown for: %s\nFrom: %s\nTo: %s\nReason: %s",
			n.MonitorName, n.ResolvedAt.Sub(n.StartedAt).Round(time.Second),
			started, n.ResolvedAt.UTC().Format(timeFormat), n.Reason)
	}

	return fmt.Sprintf("🔴 DOWN: %s\nReason: %s\nSince: %s", n.MonitorName, n.Reason, started)
}
