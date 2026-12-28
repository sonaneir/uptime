package httpserver

import (
	"context"
	"net/http"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
	"github.com/sonaneir/uptime/internal/storage"
)

// HistoryStore reads what happened to the monitors.
type HistoryStore interface {
	GetMonitor(ctx context.Context, id int64) (monitor.Monitor, error)
	ListChecks(ctx context.Context, monitorID int64, page storage.Page) ([]monitor.Check, error)
	ListIncidents(ctx context.Context, filter storage.IncidentFilter, page storage.Page) ([]monitor.Incident, error)
}

// historyHandler serves the checks and the incidents.
type historyHandler struct {
	store HistoryStore
}

// checkResponse is a check in the API format.
type checkResponse struct {
	ID         int64     `json:"id"`
	CheckedAt  time.Time `json:"checked_at"`
	DurationMS int64     `json:"duration_ms"`
	Success    bool      `json:"success"`
	Reason     string    `json:"reason,omitempty"`
}

// incidentResponse is an incident in the API format.
type incidentResponse struct {
	ID         int64      `json:"id"`
	MonitorID  int64      `json:"monitor_id"`
	Reason     string     `json:"reason"`
	StartedAt  time.Time  `json:"started_at"`
	ResolvedAt *time.Time `json:"resolved_at,omitempty"`
}

func (h historyHandler) checks(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}

	page, ok := queryPage(w, r)
	if !ok {
		return
	}

	// Without this an unknown monitor would look like one without checks.
	if _, err := h.store.GetMonitor(r.Context(), id); err != nil {
		writeMonitorError(w, r, err)
		return
	}

	checks, err := h.store.ListChecks(r.Context(), id, page)
	if err != nil {
		writeInternalError(w, r, err)
		return
	}

	items := make([]checkResponse, 0, len(checks))
	for _, c := range checks {
		items = append(items, checkResponse{
			ID:         c.ID,
			CheckedAt:  c.CheckedAt,
			DurationMS: c.Duration.Milliseconds(),
			Success:    c.Success,
			Reason:     c.Reason,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"checks": items})
}

func (h historyHandler) incidents(w http.ResponseWriter, r *http.Request) {
	monitorID, ok := queryInt(w, r, "monitor_id", 0, maxID)
	if !ok {
		return
	}

	open, ok := queryBool(w, r, "open")
	if !ok {
		return
	}

	page, ok := queryPage(w, r)
	if !ok {
		return
	}

	incidents, err := h.store.ListIncidents(r.Context(), storage.IncidentFilter{MonitorID: monitorID, Open: open}, page)
	if err != nil {
		writeInternalError(w, r, err)
		return
	}

	items := make([]incidentResponse, 0, len(incidents))
	for _, i := range incidents {
		items = append(items, incidentResponse(i))
	}

	writeJSON(w, http.StatusOK, map[string]any{"incidents": items})
}
