package httpserver

import (
	"net/http"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
	"github.com/sonaneir/uptime/internal/storage"
)

const latestChecks = 20

// monitorPage is the data of templates/monitor.html.
type monitorPage struct {
	adminMonitor
	Average string // empty when no check was successful in the last 24 hours
	Chart   responseChart
	Checks  []adminCheck
}

// adminCheck is one row of the latest checks.
type adminCheck struct {
	Level, Result string
	Time          string
	Duration      string
}

func (h *adminHandler) showMonitor(w http.ResponseWriter, r *http.Request, m monitor.Monitor) {
	now := time.Now()

	states, uptimes, err := h.currentStates(r.Context(), now)
	if err != nil {
		writePageError(w, r, err)
		return
	}

	from := chartStart(now)
	periods, err := h.store.ResponsePeriods(r.Context(), m.ID, from, from.Add(chartPeriods*chartPeriod), chartPeriod)
	if err != nil {
		writePageError(w, r, err)
		return
	}

	checks, err := h.store.ListChecks(r.Context(), m.ID, storage.Page{Limit: latestChecks})
	if err != nil {
		writePageError(w, r, err)
		return
	}

	page := monitorPage{
		adminMonitor: newAdminMonitor(m, states, uptimes),
		Average:      averageText(periods),
		Chart:        newResponseChart(periods, from),
	}
	for _, c := range checks {
		row := adminCheck{Level: "up", Result: "OK", Time: c.CheckedAt.Format(timeLayout), Duration: responseText(c.Duration)}
		if !c.Success {
			row.Level, row.Result = "down", c.Reason
		}
		page.Checks = append(page.Checks, row)
	}

	writePage(w, r, http.StatusOK, "monitor.html", page)
}

// averageText counts every successful check once, so a period with more checks weighs more.
func averageText(periods []monitor.ResponsePeriod) string {
	var sum time.Duration
	var count int
	for _, p := range periods {
		successful := p.Checks - p.Failed
		sum += p.Average * time.Duration(successful)
		count += successful
	}
	if count == 0 {
		return ""
	}

	return responseText(sum / time.Duration(count))
}
