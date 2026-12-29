package httpserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sonaneir/uptime/internal/auth"
	"github.com/sonaneir/uptime/internal/storage"
	"github.com/sonaneir/uptime/internal/testdb"
)

// newAPI returns a function that sends requests with a valid token to a service with an empty database.
func newAPI(t *testing.T, changed func()) func(method, path, body string) *httptest.ResponseRecorder {
	t.Helper()

	send, _ := newAPIWithStore(t, changed)

	return send
}

// newAPIWithStore also returns the store, for data that cannot be created through the API.
func newAPIWithStore(
	t *testing.T, changed func(),
) (func(method, path, body string) *httptest.ResponseRecorder, *storage.Store) {
	t.Helper()

	dsn := testdb.New(t)
	require.NoError(t, storage.Migrate(t.Context(), dsn))

	store, err := storage.New(t.Context(), dsn)
	require.NoError(t, err)
	t.Cleanup(store.Close)

	token := auth.NewToken()
	require.NoError(t, store.CreateToken(t.Context(), "test", auth.HashToken(token)))
	handler := NewHandler(store, Admin{}, changed)

	return func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		return rec
	}, store
}

func TestMonitorsAPI(t *testing.T) {
	changes := 0
	send := newAPI(t, func() { changes++ })

	const (
		path = "/api/v1/monitors"
		site = `{"id":1,"name":"site","type":"http","target":"https://example.com","interval":"1m0s","timeout":"10s",` +
			`"failure_threshold":3,"recovery_threshold":2,"enabled":true}`
		changed = `{"id":1,"name":"site","type":"tls","target":"example.com:443","interval":"1h0m0s","timeout":"5s",` +
			`"failure_threshold":1,"recovery_threshold":1,"cert_expiry_days":21,"enabled":false}`
	)

	// The steps run in order and share one database.
	steps := []struct {
		name, method, path, body string
		status                   int
		want                     string
	}{
		{"empty list", http.MethodGet, path, "", 200, `{"monitors":[]}`},
		{"create", http.MethodPost, path, `{"name":"site","type":"http","target":"https://example.com"}`, 201, site},
		{"duplicate", http.MethodPost, path, `{"name":"site","type":"http","target":"https://example.com"}`, 409, `{"error":"monitor name already exists"}`},
		{"list", http.MethodGet, path, "", 200, `{"monitors":[` + site + `]}`},
		{
			"update", http.MethodPut, path + "/1",
			`{"name":"site","type":"tls","target":"example.com:443","interval":"1h","timeout":"5s",` +
				`"failure_threshold":1,"recovery_threshold":1,"cert_expiry_days":21,"enabled":false}`,
			200, changed,
		},
		{"list with a disabled monitor", http.MethodGet, path, "", 200, `{"monitors":[` + changed + `]}`},
		{"monitor exists", http.MethodGet, path + "/1", "", 200, changed},
		{"monitor doesn't exist", http.MethodGet, path + "/99", "", 404, `{"error":"monitor not found"}`},
		{"update unknown", http.MethodPut, path + "/99", `{"name":"x","type":"dns","target":"example.com"}`, 404, `{"error":"monitor not found"}`},
		{"update with a bad ID", http.MethodPut, path + "/abc", `{}`, 400, `{"error":"id must be a positive integer"}`},
		{
			"apply", http.MethodPut, path,
			`{"monitors":[{"name":"dns","type":"dns","target":"example.com"},{"name":"site","type":"http","target":"https://example.com"}]}`,
			200, `{"created":["dns"],"updated":["site"],"disabled":[]}`,
		},
		{
			"apply without site", http.MethodPut, path, `{"monitors":[{"name":"dns","type":"dns","target":"example.com"}]}`,
			200, `{"created":[],"updated":[],"disabled":["site"]}`,
		},
	}

	for _, s := range steps {
		rec := send(s.method, s.path, s.body)
		require.Equal(t, s.status, rec.Code, "%s: %s", s.name, rec.Body)
		require.JSONEq(t, s.want, rec.Body.String(), s.name)
	}

	deletes := []struct {
		name, method string
		status       int
	}{
		{"delete", http.MethodDelete, 204},
		{"get after deletion", http.MethodGet, 404},
		{"delete after deletion", http.MethodDelete, 404},
	}

	for _, d := range deletes {
		rec := send(d.method, path+"/1", "")
		require.Equal(t, d.status, rec.Code, "%s: %s", d.name, rec.Body)
	}

	assert.Equal(t, 5, changes, "create, update, two applies and delete")
}

func TestMonitorsAPIInvalidInput(t *testing.T) {
	const path = "/api/v1/monitors"
	send := newAPI(t, func() { t.Error("invalid input must not change monitors") })

	tests := []struct {
		name, method, body, want string
	}{
		{"broken JSON", http.MethodPost, `{`, "invalid JSON"},
		{"two objects", http.MethodPost, `{"name":"a","type":"dns","target":"example.com"}{}`, "after the object"},
		{"unknown field", http.MethodPost, `{"name":"a","intervall":"30s"}`, "intervall"},
		{"too large", http.MethodPost, `{"name":"` + strings.Repeat("a", maxBodySize) + `"}`, "too large"},
		{"interval without a unit", http.MethodPost, `{"name":"a","type":"dns","target":"example.com","interval":"60"}`, "missing unit"},
		{"no target", http.MethodPost, `{"name":"a","type":"dns"}`, "target"},
		{"apply an empty list", http.MethodPut, `{"monitors":[]}`, "no monitors"},
		{"apply a bad monitor", http.MethodPut, `{"monitors":[{"name":"a","type":"dns","target":"example.com"},{"name":"b"}]}`, "#2"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := send(tt.method, path, tt.body)
			assert.Equal(t, http.StatusBadRequest, rec.Code)
			assert.Contains(t, rec.Body.String(), tt.want)
		})
	}

	assert.JSONEq(t, `{"monitors":[]}`, send(http.MethodGet, path, "").Body.String(), "nothing must be saved")
}

func TestMonitorsAPIRequiresToken(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut} {
		rec := httptest.NewRecorder()
		NewHandler(nil, Admin{}, nil).ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, "/api/v1/monitors", nil))
		assert.Equal(t, http.StatusUnauthorized, rec.Code, method)
	}
}
