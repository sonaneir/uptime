package httpserver

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
)

const (
	statusDays = 30
	// statusTTL is how long the status is reused. The page is public, so visitors must not load the database.
	statusTTL = 15 * time.Second
)

// StatusStore reads the public state of the monitors.
type StatusStore interface {
	Statuses(ctx context.Context, now time.Time, days int) ([]monitor.Status, error)
}

// statusHandler serves the public status as JSON and as a page.
type statusHandler struct {
	store StatusStore

	mu        sync.Mutex
	statuses  []monitor.Status
	updatedAt time.Time
}

// current returns the statuses and the time when they were read.
func (h *statusHandler) current(ctx context.Context) ([]monitor.Status, time.Time, error) {
	// Requests that come during a refresh wait here for its result instead of starting their own.
	h.mu.Lock()
	defer h.mu.Unlock()

	now := time.Now()
	if now.Sub(h.updatedAt) < statusTTL {
		return h.statuses, h.updatedAt, nil
	}

	statuses, err := h.store.Statuses(ctx, now, statusDays)
	if err != nil {
		return nil, time.Time{}, err
	}
	h.statuses, h.updatedAt = statuses, now

	return statuses, now, nil
}

type statusResponse struct {
	Name  string        `json:"name"`
	State monitor.State `json:"state"`
	Days  []dayResponse `json:"days"`
}

type dayResponse struct {
	Date   string   `json:"date"`
	Uptime *float64 `json:"uptime_percent,omitempty"`
}

func (h *statusHandler) get(w http.ResponseWriter, r *http.Request) {
	statuses, _, err := h.current(r.Context())
	if err != nil {
		writeInternalError(w, r, err)
		return
	}

	monitors := make([]statusResponse, 0, len(statuses))
	for _, s := range statuses {
		days := make([]dayResponse, 0, len(s.Days))
		for _, d := range s.Days {
			day := dayResponse{Date: d.Date.Format(time.DateOnly)}
			if uptime, ok := d.Uptime(); ok {
				day.Uptime = &uptime
			}
			days = append(days, day)
		}
		monitors = append(monitors, statusResponse{Name: s.Name, State: s.State, Days: days})
	}

	writeJSON(w, http.StatusOK, map[string]any{"monitors": monitors})
}
