package notify

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/sonaneir/uptime/internal/monitor"
)

var (
	started = time.Date(2026, 12, 29, 10, 14, 5, 0, time.UTC)

	// The alerts have characters that every channel must escape.
	downAlert = Alert{
		Down: true, Name: "A & <B>", Reason: "got <nil> & 'x'", Target: "https://example.com/health", Started: started,
	}
	upAlert = Alert{
		Name: "A & <B>", Reason: "got <nil> & 'x'", Target: "https://example.com/health",
		Started: started, Resolved: started.Add(2*time.Hour + 5*time.Minute),
	}
)

func TestNewAlert(t *testing.T) {
	resolved := started.Add(time.Hour)
	n := monitor.Notification{
		Event:       monitor.EventOpened,
		MonitorName: strings.Repeat("я", 200),
		Reason:      strings.Repeat("r", 5000),
		Target:      "https://user:SECRET@example.com/path?token=SECRET#SECRET",
		StartedAt:   started.In(time.FixedZone("Kyiv", 2*60*60)),
	}

	a := newAlert(n)
	assert.True(t, a.Down)
	assert.Equal(t, strings.Repeat("я", 99)+"…", a.Name)
	assert.Len(t, []rune(a.Reason), maxReasonLength)
	assert.Equal(t, "https://example.com/path", a.Target)
	assert.Equal(t, started, a.Started)

	n.Event, n.ResolvedAt = monitor.EventResolved, &resolved
	a = newAlert(n)
	assert.False(t, a.Down)
	assert.Equal(t, resolved, a.Resolved)
}

func TestPublicTarget(t *testing.T) {
	for _, target := range []string{"https://example.com/health", "db.example.com:5432", "example.com", "[::1]:80"} {
		assert.Equal(t, target, publicTarget(target))
	}
}

func TestAlertText(t *testing.T) {
	assert.Equal(t, "🔴 A & <B> is down\nReason: got <nil> & 'x'\nTime: 29 Dec, 10:14 UTC\n"+
		"Address: https://example.com/health", downAlert.Text())
	assert.Equal(t, "🟢 A & <B> is up again\nWas down for: 2 h 5 min\nReason: got <nil> & 'x'\n"+
		"Time: 29 Dec, 10:14 to 12:19 UTC\nAddress: https://example.com/health", upAlert.Text())

	overnight := upAlert
	overnight.Resolved = started.Add(24 * time.Hour)
	assert.Equal(t, "29 Dec, 10:14 to 30 Dec, 10:14 UTC", overnight.Period())
}
