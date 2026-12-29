package httpserver

import (
	"fmt"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
)

const (
	chartPeriod  = 30 * time.Minute
	chartPeriods = 48 // 24 hours

	// The size of the drawing. The browser stretches it to the width of the page.
	chartStep   = 10
	chartBar    = 8
	chartHeight = 100
)

// responseChart is a bar chart of the average response time. The server draws it, so it needs no scripts.
type responseChart struct {
	Width, Height int
	Bars          []chartColumn
	Top, Middle   string    // labels of the vertical axis
	Times         [3]string // labels of the horizontal axis
}

// chartColumn is one period. Its title is shown when the mouse is over it.
type chartColumn struct {
	X, Y, Width, Height int
	Failed              bool
	Title               string
}

// chartStart returns the start of the oldest period. The newest one is not over yet.
func chartStart(now time.Time) time.Time {
	return now.UTC().Truncate(chartPeriod).Add(-(chartPeriods - 1) * chartPeriod)
}

func newResponseChart(periods []monitor.ResponsePeriod, from time.Time) responseChart {
	var slowest time.Duration
	for _, p := range periods {
		slowest = max(slowest, p.Average)
	}
	top := axisTop(slowest)

	chart := responseChart{
		Width: chartPeriods * chartStep, Height: chartHeight,
		Top: responseText(top), Middle: responseText(top / 2),
	}
	for i := range chart.Times {
		chart.Times[i] = from.Add(time.Duration(i) * chartPeriods * chartPeriod / 2).Format("15:04")
	}

	for _, p := range periods {
		// Even a very fast answer is visible.
		height := max(int(chartHeight*p.Average/top), 1)
		if p.Failed == p.Checks {
			height = 0
		}

		chart.Bars = append(chart.Bars, chartColumn{
			X: int(p.Start.Sub(from)/chartPeriod) * chartStep, Y: chartHeight - height, Width: chartBar, Height: height,
			Failed: p.Failed > 0,
			Title:  p.Start.Format("2 Jan, 15:04 UTC") + ": " + periodText(p),
		})
	}

	return chart
}

func periodText(p monitor.ResponsePeriod) string {
	switch p.Failed {
	case 0:
		return responseText(p.Average)
	case p.Checks:
		return "all checks failed"
	default:
		return fmt.Sprintf("%s, %d of %d checks failed", responseText(p.Average), p.Failed, p.Checks)
	}
}

// axisTop rounds up to 10, 20, 50, 100 ms and so on, so the labels are easy to read.
func axisTop(slowest time.Duration) time.Duration {
	for unit := 10 * time.Millisecond; ; unit *= 10 {
		for _, n := range []time.Duration{1, 2, 5} {
			if slowest <= n*unit {
				return n * unit
			}
		}
	}
}

// responseText writes a response time as 85 ms or 1.25 s.
func responseText(d time.Duration) string {
	switch {
	case d < time.Millisecond:
		return "<1 ms"
	case d < time.Second:
		return fmt.Sprintf("%d ms", d.Milliseconds())
	default:
		return fmt.Sprintf("%.3g s", d.Seconds())
	}
}
