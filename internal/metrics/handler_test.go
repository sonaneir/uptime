package metrics

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func get(t *testing.T, handler http.Handler, path string) string {
	t.Helper()

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
	require.Equal(t, http.StatusOK, rec.Code, path)

	return rec.Body.String()
}

func TestHandler(t *testing.T) {
	handler := Handler(NewRegistry())

	assert.Contains(t, get(t, handler, "/metrics"), "go_goroutines ")
	assert.Contains(t, get(t, handler, "/debug/pprof/"), "goroutine")
	assert.Contains(t, get(t, handler, "/debug/pprof/goroutine?debug=1"), "TestHandler")
}
