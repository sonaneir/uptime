package httpserver

import (
	"context"
	"errors"
	"net/http"

	"github.com/sonaneir/uptime/internal/monitor"
	"github.com/sonaneir/uptime/internal/storage"
)

// MonitorStore reads and changes the list of monitors.
type MonitorStore interface {
	ListAllMonitors(ctx context.Context) ([]monitor.Monitor, error)
	GetMonitor(ctx context.Context, id int64) (monitor.Monitor, error)
	DeleteMonitor(ctx context.Context, id int64) error
	CreateMonitor(ctx context.Context, m monitor.Monitor) (int64, error)
	UpdateMonitor(ctx context.Context, m monitor.Monitor) error
	SyncMonitors(ctx context.Context, monitors []monitor.Monitor) (storage.Changes, error)
}

// monitorsHandler serves /api/v1/monitors.
type monitorsHandler struct {
	store   MonitorStore
	changed func()
}

// monitorResponse is a saved monitor in the API format.
type monitorResponse struct {
	ID int64 `json:"id"`
	monitor.Input
}

func newMonitorResponse(m monitor.Monitor) monitorResponse {
	return monitorResponse{ID: m.ID, Input: monitor.NewInput(m)}
}

func (h monitorsHandler) list(w http.ResponseWriter, r *http.Request) {
	monitors, err := h.store.ListAllMonitors(r.Context())
	if err != nil {
		writeMonitorError(w, r, err)
		return
	}

	items := make([]monitorResponse, 0, len(monitors))
	for _, m := range monitors {
		items = append(items, newMonitorResponse(m))
	}

	writeJSON(w, http.StatusOK, map[string]any{"monitors": items})
}

func (h monitorsHandler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}

	m, err := h.store.GetMonitor(r.Context(), id)
	if err != nil {
		writeMonitorError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, newMonitorResponse(m))
}

func (h monitorsHandler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}

	err := h.store.DeleteMonitor(r.Context(), id)
	if err != nil {
		writeMonitorError(w, r, err)
		return
	}

	h.changed()

	w.WriteHeader(http.StatusNoContent)
}

func (h monitorsHandler) create(w http.ResponseWriter, r *http.Request) {
	m, ok := readMonitor(w, r)
	if !ok {
		return
	}

	id, err := h.store.CreateMonitor(r.Context(), m)
	if err != nil {
		writeMonitorError(w, r, err)
		return
	}
	m.ID = id
	h.changed()

	writeJSON(w, http.StatusCreated, newMonitorResponse(m))
}

func (h monitorsHandler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}

	m, ok := readMonitor(w, r)
	if !ok {
		return
	}
	m.ID = id

	if err := h.store.UpdateMonitor(r.Context(), m); err != nil {
		writeMonitorError(w, r, err)
		return
	}
	h.changed()

	writeJSON(w, http.StatusOK, newMonitorResponse(m))
}

// apply makes the monitors match the list in the request.
func (h monitorsHandler) apply(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Monitors []monitor.Input `json:"monitors"`
	}
	if !readJSON(w, r, &body) {
		return
	}

	monitors, err := monitor.FromInputs(body.Monitors)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	changes, err := h.store.SyncMonitors(r.Context(), monitors)
	if err != nil {
		writeMonitorError(w, r, err)
		return
	}

	h.changed()

	writeJSON(w, http.StatusOK, map[string][]string{
		"created":  emptyIfNil(changes.Created),
		"updated":  emptyIfNil(changes.Updated),
		"disabled": emptyIfNil(changes.Disabled),
	})
}

// readMonitor reads a valid monitor from the request. When it returns false, the error is already sent.
func readMonitor(w http.ResponseWriter, r *http.Request) (monitor.Monitor, bool) {
	var in monitor.Input
	if !readJSON(w, r, &in) {
		return monitor.Monitor{}, false
	}

	m, err := in.Monitor()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return monitor.Monitor{}, false
	}

	return m, true
}

// writeMonitorError chooses the status for an error of the store.
func writeMonitorError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, storage.ErrMonitorNotFound):
		writeError(w, http.StatusNotFound, storage.ErrMonitorNotFound.Error())
	case errors.Is(err, storage.ErrDuplicateName):
		writeError(w, http.StatusConflict, storage.ErrDuplicateName.Error())
	default:
		writeInternalError(w, r, err)
	}
}

// emptyIfNil makes JSON show [] and not null.
func emptyIfNil(names []string) []string {
	if names == nil {
		return []string{}
	}

	return names
}
