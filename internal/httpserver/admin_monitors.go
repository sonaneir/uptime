package httpserver

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/sonaneir/uptime/internal/monitor"
	"github.com/sonaneir/uptime/internal/storage"
)

// adminMonitor is one row of the list.
type adminMonitor struct {
	monitor.Monitor
	Level  string // CSS class
	State  string
	Uptime string // empty when there are no checks
	Every  string
}

func (h *adminHandler) monitors(w http.ResponseWriter, r *http.Request) {
	monitors, err := h.store.ListAllMonitors(r.Context())
	if err != nil {
		writePageError(w, r, err)
		return
	}

	states, uptimes, err := h.currentStates(r.Context(), time.Now())
	if err != nil {
		writePageError(w, r, err)
		return
	}

	writePage(w, r, http.StatusOK, "admin.html", newAdminMonitors(monitors, states, uptimes))
}

// currentStates returns the state and the uptime of every enabled monitor by its ID.
func (h *adminHandler) currentStates(ctx context.Context, now time.Time) (map[int64]monitor.State, map[int64]string, error) {
	states, err := h.store.MonitorStates(ctx, now)
	if err != nil {
		return nil, nil, err
	}

	// The days are counted for the status page anyway, so its copy is used. The states above are always fresh.
	statuses, _, err := h.status.current(ctx)
	if err != nil {
		return nil, nil, err
	}

	uptimes := make(map[int64]string, len(statuses))
	for _, s := range statuses {
		if total := s.Total(); total.Checks > 0 {
			uptimes[s.ID] = uptimeText(total)
		}
	}

	return states, uptimes, nil
}

func newAdminMonitor(m monitor.Monitor, states map[int64]monitor.State, uptimes map[int64]string) adminMonitor {
	row := adminMonitor{Monitor: m, Every: intervalText(m.Interval), Level: "off", State: "Off"}
	if m.Enabled {
		row.Level, row.State = stateText(states[m.ID])
		row.Uptime = uptimes[m.ID]
	}

	return row
}

// newAdminMonitors puts the monitors that are down first and the disabled ones last.
func newAdminMonitors(monitors []monitor.Monitor, states map[int64]monitor.State, uptimes map[int64]string) []adminMonitor {
	rows := make([]adminMonitor, 0, len(monitors))
	for _, m := range monitors {
		rows = append(rows, newAdminMonitor(m, states, uptimes))
	}

	order := func(row adminMonitor) int {
		if !row.Enabled {
			return 3
		}
		return urgency(states[row.ID])
	}
	slices.SortStableFunc(rows, func(a, b adminMonitor) int { return cmp.Compare(order(a), order(b)) })

	return rows
}

// withMonitor finds the monitor from the path and passes it to next.
func (h *adminHandler) withMonitor(next func(http.ResponseWriter, *http.Request, monitor.Monitor)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
		if err != nil {
			http.Error(w, "monitor not found", http.StatusNotFound)
			return
		}

		m, err := h.store.GetMonitor(r.Context(), id)
		if err != nil {
			writeAdminError(w, r, err)
			return
		}

		next(w, r, m)
	}
}

func writeAdminError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, storage.ErrMonitorNotFound) {
		http.Error(w, "monitor not found", http.StatusNotFound)
		return
	}

	writePageError(w, r, err)
}

// showChanges applies a saved change and opens the list.
func (h *adminHandler) showChanges(w http.ResponseWriter, r *http.Request) {
	h.changed()
	http.Redirect(w, r, adminPath, http.StatusSeeOther)
}

func (h *adminHandler) newMonitor(w http.ResponseWriter, r *http.Request) {
	in := monitor.Input{Type: string(monitor.TypeHTTP)}
	writePage(w, r, http.StatusOK, "form.html", newMonitorForm(0, formValues(in), "", ""))
}

func (h *adminHandler) editMonitor(w http.ResponseWriter, r *http.Request, m monitor.Monitor) {
	writePage(w, r, http.StatusOK, "form.html", newMonitorForm(m.ID, formValues(monitor.NewInput(m)), "", ""))
}

func (h *adminHandler) createMonitor(w http.ResponseWriter, r *http.Request) {
	h.saveMonitor(w, r, monitor.Monitor{Enabled: true})
}

func (h *adminHandler) updateMonitor(w http.ResponseWriter, r *http.Request, m monitor.Monitor) {
	h.saveMonitor(w, r, m)
}

// saveMonitor saves the form. It takes the ID and the switch from old, because the form does not have them.
func (h *adminHandler) saveMonitor(w http.ResponseWriter, r *http.Request, old monitor.Monitor) {
	m, err := readForm(r)
	if err == nil {
		m.ID, m.Enabled = old.ID, old.Enabled
		if m.ID == 0 {
			_, err = h.store.CreateMonitor(r.Context(), m)
		} else {
			err = h.store.UpdateMonitor(r.Context(), m)
		}
	}

	if field, message, ok := formError(err); ok {
		values := make(map[string]string, len(monitorFields))
		for _, f := range monitorFields {
			values[f.Name] = r.PostFormValue(f.Name)
		}
		writePage(w, r, http.StatusUnprocessableEntity, "form.html", newMonitorForm(old.ID, values, field, message))
		return
	}

	if err != nil {
		writeAdminError(w, r, err)
		return
	}

	h.showChanges(w, r)
}

func (h *adminHandler) enableMonitor(w http.ResponseWriter, r *http.Request, m monitor.Monitor) {
	enabled, err := strconv.ParseBool(r.PostFormValue("enabled"))
	if err != nil {
		http.Error(w, "enabled must be true or false", http.StatusBadRequest)
		return
	}

	m.Enabled = enabled
	if err := h.store.UpdateMonitor(r.Context(), m); err != nil {
		writeAdminError(w, r, err)
		return
	}

	h.showChanges(w, r)
}

func (h *adminHandler) confirmDelete(w http.ResponseWriter, r *http.Request, m monitor.Monitor) {
	writePage(w, r, http.StatusOK, "delete.html", m)
}

func (h *adminHandler) deleteMonitor(w http.ResponseWriter, r *http.Request, m monitor.Monitor) {
	if err := h.store.DeleteMonitor(r.Context(), m.ID); err != nil {
		writeAdminError(w, r, err)
		return
	}

	h.showChanges(w, r)
}

// intervalText writes 1m0s as 1m and 12h0m0s as 12h.
func intervalText(d time.Duration) string {
	text := d.String()
	if d == 0 {
		return text
	}
	if d%time.Minute == 0 {
		text = text[:len(text)-len("0s")]
	}
	if d%time.Hour == 0 {
		text = text[:len(text)-len("0m")]
	}

	return text
}
