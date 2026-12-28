package httpserver

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
	"github.com/sonaneir/uptime/internal/storage"
)

// MaintenanceStore reads and changes the maintenance windows.
type MaintenanceStore interface {
	ListMaintenanceWindows(ctx context.Context) ([]monitor.MaintenanceWindow, error)
	DeleteMaintenanceWindow(ctx context.Context, id int64) error
	CreateMaintenanceWindow(ctx context.Context, w monitor.MaintenanceWindow) (int64, error)
}

// maintenanceHandler serves /api/v1/maintenance-windows.
type maintenanceHandler struct {
	store MaintenanceStore
}

// windowInput is a new window in the API format.
type windowInput struct {
	MonitorID *int64    `json:"monitor_id,omitempty"`
	StartsAt  time.Time `json:"starts_at"`
	EndsAt    time.Time `json:"ends_at"`
	Reason    string    `json:"reason,omitempty"`
}

// windowResponse is a saved window in the API format.
type windowResponse struct {
	ID int64 `json:"id"`
	windowInput
}

func newWindowResponse(w monitor.MaintenanceWindow) windowResponse {
	return windowResponse{
		ID: w.ID,
		windowInput: windowInput{
			MonitorID: w.MonitorID,
			StartsAt:  w.StartsAt,
			EndsAt:    w.EndsAt,
			Reason:    w.Reason,
		},
	}
}

func (h maintenanceHandler) create(w http.ResponseWriter, r *http.Request) {
	var in windowInput

	if !readJSON(w, r, &in) {
		return
	}

	mw := monitor.MaintenanceWindow{
		MonitorID: in.MonitorID,
		StartsAt:  in.StartsAt.UTC(),
		EndsAt:    in.EndsAt.UTC(),
		Reason:    in.Reason,
	}

	if err := mw.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	id, err := h.store.CreateMaintenanceWindow(r.Context(), mw)
	// The ID comes from the body and not from the path, so this is a 400 and not a 404.
	if errors.Is(err, storage.ErrMonitorNotFound) {
		writeError(w, http.StatusBadRequest, storage.ErrMonitorNotFound.Error())
		return
	}

	if err != nil {
		writeInternalError(w, r, err)
		return
	}
	mw.ID = id

	writeJSON(w, http.StatusCreated, newWindowResponse(mw))
}

func (h maintenanceHandler) list(w http.ResponseWriter, r *http.Request) {
	windows, err := h.store.ListMaintenanceWindows(r.Context())
	if err != nil {
		writeInternalError(w, r, err)
		return
	}

	items := make([]windowResponse, 0, len(windows))
	for _, mw := range windows {
		items = append(items, newWindowResponse(mw))
	}

	writeJSON(w, http.StatusOK, map[string]any{"maintenance_windows": items})
}

func (h maintenanceHandler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}

	err := h.store.DeleteMaintenanceWindow(r.Context(), id)
	if errors.Is(err, storage.ErrWindowNotFound) {
		writeError(w, http.StatusNotFound, storage.ErrWindowNotFound.Error())
		return
	}

	if err != nil {
		writeInternalError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
