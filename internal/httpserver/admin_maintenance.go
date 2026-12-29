package httpserver

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/sonaneir/uptime/internal/monitor"
	"github.com/sonaneir/uptime/internal/storage"
)

const (
	maintenancePath = adminPath + "/maintenance"
	pastWindows     = 20
	// formTimeLayout is how the browser sends a date with a time. It has no time zone, so the labels say UTC.
	formTimeLayout = "2006-01-02T15:04"
)

// adminWindow is one row of the list.
type adminWindow struct {
	ID      int64
	Level   string // CSS class
	State   string
	Monitor string
	Reason  string
	Period  string
	Lasts   string
	Action  string // the last part of the address of the button, empty for a past window
	Button  string // the text of the button
}

func (h *adminHandler) maintenance(w http.ResponseWriter, r *http.Request) {
	windows, err := h.store.ListMaintenanceWindows(r.Context())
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

	writePage(w, r, http.StatusOK, "maintenance.html", newAdminWindows(windows, names, time.Now()))
}

// newAdminWindows puts the current windows first, then the planned ones and then the latest past ones.
// It takes the windows sorted from new to old.
func newAdminWindows(windows []monitor.MaintenanceWindow, names map[int64]string, now time.Time) []adminWindow {
	var current, planned, past []adminWindow
	for _, mw := range windows {
		row := adminWindow{
			ID: mw.ID, Monitor: "All monitors", Reason: mw.Reason,
			Period: periodBounds(mw.StartsAt, mw.EndsAt),
			Lasts:  monitor.DurationText(mw.EndsAt.Sub(mw.StartsAt)),
		}
		if mw.MonitorID != nil {
			row.Monitor = names[*mw.MonitorID]
		}

		switch {
		case mw.StartsAt.After(now):
			row.Level, row.State, row.Action, row.Button = "unknown", "Planned", "delete", "Delete"
			planned = append(planned, row)
		case mw.EndsAt.After(now):
			row.Level, row.State, row.Action, row.Button = "maintenance", "Now", "end", "End now"
			current = append(current, row)
		case len(past) < pastWindows:
			row.Level, row.State = "off", "Past"
			past = append(past, row)
		}
	}
	slices.Reverse(planned) // the next one first

	return slices.Concat(current, planned, past)
}

// periodBounds writes the date once when both times are on the same day.
func periodBounds(start, end time.Time) string {
	if start.Format(time.DateOnly) == end.Format(time.DateOnly) {
		return start.Format("2 Jan 2006, 15:04") + " – " + end.Format("15:04 UTC")
	}

	return start.Format(timeLayout) + " – " + end.Format(timeLayout)
}

func (h *adminHandler) newWindow(w http.ResponseWriter, r *http.Request) {
	now := time.Now().UTC()

	h.writeWindowForm(w, r, http.StatusOK, map[string]string{
		"starts_at": now.Format(formTimeLayout),
		"ends_at":   now.Add(time.Hour).Format(formTimeLayout),
	}, nil)
}

func (h *adminHandler) createWindow(w http.ResponseWriter, r *http.Request) {
	mw, err := readWindowForm(r)
	if err == nil {
		_, err = h.store.CreateMaintenanceWindow(r.Context(), mw)
		if errors.Is(err, storage.ErrMonitorNotFound) {
			err = &monitor.FieldError{Field: "monitor_id", Err: storage.ErrMonitorNotFound}
		}
	}

	if err != nil {
		values := make(map[string]string)
		for _, name := range []string{"monitor_id", "starts_at", "ends_at", "reason"} {
			values[name] = r.PostFormValue(name)
		}
		h.writeWindowForm(w, r, http.StatusUnprocessableEntity, values, err)
		return
	}

	http.Redirect(w, r, maintenancePath, http.StatusSeeOther)
}

// writeWindowForm sends the form for a new window. An error of a field is shown under it.
func (h *adminHandler) writeWindowForm(w http.ResponseWriter, r *http.Request, status int, values map[string]string, err error) {
	wrong, message, ok := formError(err)
	if err != nil && !ok {
		writePageError(w, r, err)
		return
	}

	monitors, err := h.store.ListAllMonitors(r.Context())
	if err != nil {
		writePageError(w, r, err)
		return
	}

	options := []formOption{{"", "All monitors"}}
	for _, m := range monitors {
		options = append(options, formOption{strconv.FormatInt(m.ID, 10), m.Name})
	}

	form := adminForm{
		Title: "Plan maintenance", Action: maintenancePath, Submit: "Save", Section: "maintenance", Cancel: maintenancePath,
	}
	form.setFields([]formField{
		{Name: "monitor_id", Label: "Monitor", Class: "wide", Options: options},
		{Name: "starts_at", Label: "Start, UTC", Class: "moment", Type: "datetime-local", Required: true},
		{Name: "ends_at", Label: "End, UTC", Class: "moment", Type: "datetime-local", Required: true},
		{Name: "reason", Label: "Reason", Class: "wide", Hint: "Only you see it."},
	}, values, wrong, message)
	writePage(w, r, status, "form.html", form)
}

func readWindowForm(r *http.Request) (monitor.MaintenanceWindow, error) {
	mw := monitor.MaintenanceWindow{Reason: strings.TrimSpace(r.PostFormValue("reason"))}

	if text := r.PostFormValue("monitor_id"); text != "" {
		id, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return mw, &monitor.FieldError{Field: "monitor_id", Err: storage.ErrMonitorNotFound}
		}
		mw.MonitorID = &id
	}

	for name, dst := range map[string]*time.Time{"starts_at": &mw.StartsAt, "ends_at": &mw.EndsAt} {
		t, err := time.Parse(formTimeLayout, r.PostFormValue(name))
		if err != nil {
			return mw, &monitor.FieldError{Field: name, Err: errors.New("must be a date and a time")}
		}
		*dst = t
	}

	// Both times are set, so only their order can be wrong.
	if err := mw.Validate(); err != nil {
		return mw, &monitor.FieldError{Field: "ends_at", Err: errors.New("must be later than the start")}
	}

	return mw, nil
}

func (h *adminHandler) endWindow(w http.ResponseWriter, r *http.Request) {
	h.changeWindow(w, r, func(id int64) error {
		return h.store.EndMaintenanceWindow(r.Context(), id, time.Now())
	})
}

func (h *adminHandler) deleteWindow(w http.ResponseWriter, r *http.Request) {
	h.changeWindow(w, r, func(id int64) error {
		return h.store.DeleteMaintenanceWindow(r.Context(), id)
	})
}

func (h *adminHandler) changeWindow(w http.ResponseWriter, r *http.Request, change func(id int64) error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err == nil {
		err = change(id)
	} else {
		err = storage.ErrWindowNotFound
	}

	// A window that is already gone or over is what the owner wanted, for example after a double click.
	if err != nil && !errors.Is(err, storage.ErrWindowNotFound) {
		writePageError(w, r, err)
		return
	}

	http.Redirect(w, r, maintenancePath, http.StatusSeeOther)
}
