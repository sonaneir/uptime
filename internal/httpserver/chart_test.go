package httpserver

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/sonaneir/uptime/internal/monitor"
)

func TestResponseChart(t *testing.T) {
	from := chartStart(time.Date(2026, 12, 30, 12, 10, 0, 0, time.UTC))
	assert.Equal(t, time.Date(2026, 12, 29, 12, 30, 0, 0, time.UTC), from)

	chart := newResponseChart([]monitor.ResponsePeriod{
		{Start: from, Checks: 30, Average: 100 * time.Millisecond},
		{Start: from.Add(chartPeriod), Checks: 30, Failed: 2, Average: 150 * time.Millisecond},
		{Start: from.Add(3 * chartPeriod), Checks: 5, Failed: 5},
		{Start: from.Add(47 * chartPeriod), Checks: 5, Average: time.Microsecond},
	}, from)

	assert.Equal(t, responseChart{
		Width: 480, Height: 100, Top: "200 ms", Middle: "100 ms", Times: [3]string{"12:30", "00:30", "12:30"},
		Bars: []chartColumn{
			{X: 0, Y: 50, Width: 8, Height: 50, Title: "29 Dec, 12:30 UTC: 100 ms"},
			{X: 10, Y: 25, Width: 8, Height: 75, Failed: true, Title: "29 Dec, 13:00 UTC: 150 ms, 2 of 30 checks failed"},
			{X: 30, Y: 100, Width: 8, Height: 0, Failed: true, Title: "29 Dec, 14:00 UTC: all checks failed"},
			{X: 470, Y: 99, Width: 8, Height: 1, Title: "30 Dec, 12:00 UTC: <1 ms"},
		},
	}, chart)
}

func TestAxisTop(t *testing.T) {
	for slowest, want := range map[time.Duration]time.Duration{
		0:                      10 * time.Millisecond,
		20 * time.Millisecond:  20 * time.Millisecond,
		21 * time.Millisecond:  50 * time.Millisecond,
		600 * time.Millisecond: time.Second,
		12 * time.Second:       20 * time.Second,
	} {
		assert.Equal(t, want, axisTop(slowest), slowest)
	}
}

func TestResponseText(t *testing.T) {
	for d, want := range map[time.Duration]string{
		500 * time.Microsecond: "<1 ms", 85 * time.Millisecond: "85 ms", 1250 * time.Millisecond: "1.25 s", 10 * time.Second: "10 s",
	} {
		assert.Equal(t, want, responseText(d))
	}
}
