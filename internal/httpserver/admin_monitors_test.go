package httpserver

import (
	"maps"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sonaneir/uptime/internal/monitor"
)

// shopForm returns what the browser sends for a valid monitor, with some fields replaced.
func shopForm(replace map[string]string) url.Values {
	fields := map[string]string{
		"name": "Shop", "type": "http", "target": "https://shop.example.com", "interval": "1m", "timeout": "10s",
		"failure_threshold": "3", "recovery_threshold": "2", "expected_status": "204", "cert_expiry_days": "21",
	}
	maps.Copy(fields, replace)

	form := url.Values{}
	for name, value := range fields {
		form.Set(name, value)
	}

	return form
}

func TestAdminManagesMonitors(t *testing.T) {
	changes := 0
	b, store := newAdmin(t, func() { changes++ })
	b.signIn()

	const path = adminPath + "/monitors"
	post := func(path string, form url.Values) {
		t.Helper()
		rec := b.send(http.MethodPost, path, form)
		require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body)
		require.Equal(t, adminPath, rec.Header().Get("Location"))
	}

	post(path, shopForm(nil))
	want := monitor.Monitor{
		ID: 1, Name: "Shop", Type: monitor.TypeHTTP, Target: "https://shop.example.com", Interval: time.Minute,
		Timeout: 10 * time.Second, FailureThreshold: 3, RecoveryThreshold: 2, ExpectedStatus: 204, Enabled: true,
	}
	got, err := store.GetMonitor(t.Context(), 1)
	require.NoError(t, err)
	assert.Equal(t, want, got, "the field for tls must be left out")

	post(path+"/1/enabled", url.Values{"enabled": {"false"}})
	assert.Contains(t, b.send(http.MethodGet, adminPath, nil).Body.String(), `<span class="state">Off</span>`)

	// The form has no switch, so saving it must not turn the monitor on.
	page := b.send(http.MethodGet, path+"/1/edit", nil).Body.String()
	assert.Contains(t, page, `value="https://shop.example.com"`)
	assert.Contains(t, page, `value="204"`)
	post(path+"/1", shopForm(map[string]string{"name": "New shop"}))
	want.Name, want.Enabled = "New shop", false
	got, err = store.GetMonitor(t.Context(), 1)
	require.NoError(t, err)
	assert.Equal(t, want, got)

	assert.Contains(t, b.send(http.MethodGet, path+"/1/delete", nil).Body.String(), "Delete New shop?")
	_, err = store.GetMonitor(t.Context(), 1)
	require.NoError(t, err, "opening the question must not delete")

	post(path+"/1/delete", nil)
	assert.Equal(t, http.StatusNotFound, b.send(http.MethodGet, path+"/1", nil).Code)
	assert.Equal(t, 4, changes, "create, switch, update and delete")
}

func TestAdminFormErrors(t *testing.T) {
	b, store := newAdmin(t, func() {})
	b.signIn()
	require.Equal(t, http.StatusSeeOther, b.send(http.MethodPost, adminPath+"/monitors", shopForm(nil)).Code)

	tests := []struct {
		field, value, want string
	}{
		{"name", " ", "Name must not be empty"},
		{"name", "Shop", "This name is already used"},
		{"target", "shop.example.com", "Must be a URL like https://example.com"},
		{"type", "ftp", "Unknown monitor type"},
		{"interval", "60", "Missing unit in duration"},
		{"timeout", "2m", "Timeout must be shorter than interval"},
		{"failure_threshold", "many", "Must be a whole number from 1 to 10000"},
		{"expected_status", "99999999999", "Must be a whole number from 1 to 10000"},
	}

	for _, tt := range tests {
		t.Run(tt.field+" "+tt.value, func(t *testing.T) {
			form := shopForm(map[string]string{"name": "Second"})
			form.Set(tt.field, tt.value)

			rec := b.send(http.MethodPost, adminPath+"/monitors", form)
			assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
			assert.Contains(t, rec.Body.String(), `<p class="error" id="`+tt.field+`-hint">`+tt.want)
			assert.Contains(t, rec.Body.String(), `value="2"`, "the other fields must keep their values")
		})
	}

	monitors, err := store.ListAllMonitors(t.Context())
	require.NoError(t, err)
	assert.Len(t, monitors, 1)
}

func TestAdminMonitorsNeedSession(t *testing.T) {
	b, store := newAdmin(t, func() { t.Error("nothing must change") })
	id, err := store.CreateMonitor(t.Context(), monitor.Monitor{
		Name: "site", Type: monitor.TypeDNS, Target: "example.com", Interval: time.Minute, Timeout: time.Second,
		FailureThreshold: 1, RecoveryThreshold: 1, Enabled: true,
	})
	require.NoError(t, err)

	assert.Equal(t, loginPath, b.send(http.MethodGet, adminPath+"/monitors/1", nil).Header().Get("Location"))
	for _, path := range []string{"", "/1", "/1/enabled", "/1/delete"} {
		rec := b.send(http.MethodPost, adminPath+"/monitors"+path, shopForm(map[string]string{"enabled": "false"}))
		assert.Equal(t, loginPath, rec.Header().Get("Location"), path)
	}

	rec := b.send(http.MethodPost, adminPath+"/monitors/1/enabled", nil, "HX-Request", "true")
	assert.Equal(t, loginPath, rec.Header().Get("HX-Redirect"))

	b.signIn()
	rec = b.send(http.MethodPost, adminPath+"/monitors/1/delete", nil, "Sec-Fetch-Site", "cross-site")
	assert.Equal(t, http.StatusForbidden, rec.Code)

	m, err := store.GetMonitor(t.Context(), id)
	require.NoError(t, err)
	assert.True(t, m.Enabled)
}

func TestAdminMonitorPage(t *testing.T) {
	b, store := newAdmin(t, func() {})
	b.signIn()
	require.Equal(t, http.StatusSeeOther, b.send(http.MethodPost, adminPath+"/monitors", shopForm(nil)).Code)

	page := b.send(http.MethodGet, adminPath+"/monitors/1", nil).Body.String()
	assert.Contains(t, page, "There were no checks.")
	assert.NotContains(t, page, "Latest checks")

	now := time.Now()
	for i := range latestChecks {
		require.NoError(t, store.SaveCheck(t.Context(), monitor.CheckResult{
			MonitorID: 1, CheckedAt: now, Duration: 120 * time.Millisecond, Success: i > 0,
		}))
	}
	require.NoError(t, store.SaveCheck(t.Context(), monitor.CheckResult{
		MonitorID: 1, CheckedAt: now, Duration: 10 * time.Second, Reason: "<b>timeout</b>",
	}))

	page = b.send(http.MethodGet, adminPath+"/monitors/1", nil).Body.String()
	assert.Contains(t, page, "<dd>120 ms</dd>", "the average without the failures")
	assert.Contains(t, page, "&lt;b&gt;timeout")
	assert.Contains(t, page, "120 ms, 2 of 21 checks failed</title>")
	assert.Equal(t, latestChecks, strings.Count(page, `class="time"`))
	assert.NotContains(t, page, "style=", "the policy blocks inline styles")

	assert.Equal(t, http.StatusNotFound, b.send(http.MethodGet, adminPath+"/monitors/9", nil).Code)
}

func TestAdminMonitorsOrder(t *testing.T) {
	rows := newAdminMonitors([]monitor.Monitor{
		{ID: 1, Name: "a", Enabled: false},
		{ID: 2, Name: "b", Enabled: true},
		{ID: 3, Name: "c", Enabled: true},
		{ID: 4, Name: "d", Enabled: true},
		{ID: 5, Name: "e", Enabled: true},
	}, map[int64]monitor.State{2: monitor.StateUp, 3: monitor.StateMaintenance, 4: monitor.StateDown}, map[int64]string{1: "100%", 2: "99.5%"})

	var got []string
	for _, row := range rows {
		got = append(got, row.Name+" "+row.State+" "+row.Uptime)
	}
	assert.Equal(t, []string{"d Down ", "c Maintenance ", "b Up 99.5%", "e No data ", "a Off "}, got)
}

func TestIntervalText(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0: "0s", 30 * time.Second: "30s", 90 * time.Second: "1m30s", 10 * time.Minute: "10m", 12 * time.Hour: "12h", 90 * time.Minute: "1h30m",
	} {
		assert.Equal(t, want, intervalText(d))
	}
}
