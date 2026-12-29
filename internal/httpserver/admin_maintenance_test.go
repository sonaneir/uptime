package httpserver

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sonaneir/uptime/internal/monitor"
)

func windowForm(monitorID, startsAt, endsAt string) url.Values {
	return url.Values{"monitor_id": {monitorID}, "starts_at": {startsAt}, "ends_at": {endsAt}, "reason": {"New <disk>"}}
}

func TestAdminMaintenance(t *testing.T) {
	b, store := newAdmin(t, func() {})
	b.signIn()
	require.Equal(t, http.StatusSeeOther, b.send(http.MethodPost, adminPath+"/monitors", shopForm(nil)).Code)

	page := func() string { return b.send(http.MethodGet, maintenancePath, nil).Body.String() }
	post := func(path string, form url.Values) {
		t.Helper()
		rec := b.send(http.MethodPost, maintenancePath+path, form)
		require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body)
		require.Equal(t, maintenancePath, rec.Header().Get("Location"))
	}
	assert.Contains(t, page(), "Nothing is planned.")
	assert.Contains(t, b.send(http.MethodGet, maintenancePath+"/new", nil).Body.String(), `<option value="1">Shop</option>`)

	now := time.Now().UTC()
	post("", windowForm("1", now.Add(-time.Hour).Format(formTimeLayout), now.Add(time.Hour).Format(formTimeLayout)))
	post("", windowForm("", "2100-01-02T10:00", "2100-01-02T12:30"))

	windows, err := store.ListMaintenanceWindows(t.Context())
	require.NoError(t, err)
	require.Len(t, windows, 2)
	assert.Nil(t, windows[0].MonitorID)
	assert.Equal(t, time.Date(2100, 1, 2, 10, 0, 0, 0, time.UTC), windows[0].StartsAt)
	assert.Equal(t, "New <disk>", windows[0].Reason)
	assert.Equal(t, int64(1), *windows[1].MonitorID)

	text := page()
	assert.Contains(t, text, "New &lt;disk&gt;")
	assert.Contains(t, text, "2 h 30 min")
	assert.Contains(t, text, "2 Jan 2100, 10:00 – 12:30 UTC")
	assert.Contains(t, text, maintenancePath+"/1/end")
	assert.Contains(t, text, maintenancePath+"/2/delete")

	for range 2 { // a double click is fine
		post("/1/end", nil)
		post("/2/delete", nil)
	}
	windows, err = store.ListMaintenanceWindows(t.Context())
	require.NoError(t, err)
	require.Len(t, windows, 1, "an ended window stays, because its checks do not count in the uptime")
	assert.WithinDuration(t, time.Now(), windows[0].EndsAt, time.Minute)
	assert.Contains(t, page(), `<span class="state">Past</span>`)
}

func TestAdminMaintenanceFormErrors(t *testing.T) {
	b, store := newAdmin(t, nil)
	b.signIn()

	for _, tt := range []struct {
		monitorID, startsAt, endsAt, field, want string
	}{
		{"", "", "2100-01-02T12:30", "starts_at", "Must be a date and a time"},
		{"", "2100-01-02T12:30", "tomorrow", "ends_at", "Must be a date and a time"},
		{"", "2100-01-02T12:30", "2100-01-02T12:30", "ends_at", "Must be later than the start"},
		{"9", "2100-01-02T12:30", "2100-01-02T13:30", "monitor_id", "Monitor not found"},
		{"x", "2100-01-02T12:30", "2100-01-02T13:30", "monitor_id", "Monitor not found"},
	} {
		rec := b.send(http.MethodPost, maintenancePath, windowForm(tt.monitorID, tt.startsAt, tt.endsAt))
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Contains(t, rec.Body.String(), `<p class="error" id="`+tt.field+`-hint">`+tt.want)
		assert.Contains(t, rec.Body.String(), `value="New &lt;disk&gt;"`, "the other fields must keep their values")
	}

	windows, err := store.ListMaintenanceWindows(t.Context())
	require.NoError(t, err)
	assert.Empty(t, windows)
}

func TestAdminMaintenanceNeedsSession(t *testing.T) {
	b, _ := newAdmin(t, nil)

	for _, path := range []string{"", "/new"} {
		assert.Equal(t, loginPath, b.send(http.MethodGet, maintenancePath+path, nil).Header().Get("Location"), path)
	}
	for _, path := range []string{"", "/1/end", "/1/delete"} {
		assert.Equal(t, loginPath, b.send(http.MethodPost, maintenancePath+path, nil).Header().Get("Location"), path)
	}
}

func TestAdminWindowsOrder(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	window := func(id int64, start, end int) monitor.MaintenanceWindow {
		return monitor.MaintenanceWindow{ID: id, StartsAt: now.Add(time.Duration(start) * time.Hour), EndsAt: now.Add(time.Duration(end) * time.Hour)}
	}

	rows := newAdminWindows([]monitor.MaintenanceWindow{
		window(5, 48, 49), window(4, 24, 25), window(3, 0, 1), window(2, -2, 0), window(1, -4, -3),
	}, nil, now)

	var got []string
	for _, row := range rows {
		got = append(got, row.State+" "+row.Action)
	}
	assert.Equal(t, []string{"Now end", "Planned delete", "Planned delete", "Past ", "Past "}, got)
	assert.Equal(t, int64(4), rows[1].ID, "the next one first")
	assert.Equal(t, int64(2), rows[3].ID, "the latest one first")
}
