package httpserver

import (
	"net/http"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
	"github.com/sonaneir/uptime/internal/storage"
)

const (
	incidentsPerPage = 50
	timeLayout       = "2 Jan 2006, 15:04 UTC"
)

// incidentsPage is the data of templates/incidents.html.
type incidentsPage struct {
	Incidents []adminIncident
	Older     int64 // the "before" of the next page, 0 on the last one
}

// adminIncident is one row of the list.
type adminIncident struct {
	Level   string // CSS class
	State   string
	Monitor string
	Reason  string
	Started string
	Lasted  string
}

func (h *adminHandler) incidents(w http.ResponseWriter, r *http.Request) {
	before, ok := queryInt(w, r, "before", 0, maxID)
	if !ok {
		return
	}

	// One more row than fits tells whether there is a next page.
	incidents, err := h.store.ListIncidents(r.Context(), storage.IncidentFilter{}, storage.Page{Before: before, Limit: incidentsPerPage + 1})
	if err != nil {
		writePageError(w, r, err)
		return
	}

	monitors, err := h.store.ListAllMonitors(r.Context())
	if err != nil {
		writePageError(w, r, err)
		return
	}

	names := make(map[int64]string, len(monitors))
	for _, m := range monitors {
		names[m.ID] = m.Name
	}

	writePage(w, r, http.StatusOK, "incidents.html", newIncidentsPage(incidents, names, time.Now()))
}

func newIncidentsPage(incidents []monitor.Incident, names map[int64]string, now time.Time) incidentsPage {
	var page incidentsPage
	if len(incidents) > incidentsPerPage {
		incidents = incidents[:incidentsPerPage]
		page.Older = incidents[incidentsPerPage-1].ID
	}

	for _, i := range incidents {
		row := adminIncident{
			Level: "off", State: "Resolved", Monitor: names[i.MonitorID], Reason: i.Reason, Started: i.StartedAt.Format(timeLayout),
		}

		end := now
		if i.ResolvedAt != nil {
			end = *i.ResolvedAt
		} else {
			row.Level, row.State = "down", "Open"
		}
		row.Lasted = monitor.DurationText(end.Sub(i.StartedAt))

		page.Incidents = append(page.Incidents, row)
	}

	return page
}
