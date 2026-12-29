package notify

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestSlack(t *testing.T, handler http.HandlerFunc) (*Slack, *httptest.Server) {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	slack := NewSlack(server.URL + "/services/SECRET")

	return slack, server
}

func TestSlackSend(t *testing.T) {
	var path string
	var body map[string]string

	slack, _ := newTestSlack(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		_, _ = w.Write([]byte("ok"))
	})

	require.NoError(t, slack.Send(t.Context(), "a < b"))
	assert.Equal(t, "/services/SECRET", path)
	assert.Equal(t, map[string]string{"text": "a &lt; b"}, body)
}

func TestSlackRejected(t *testing.T) {
	slack, _ := newTestSlack(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("no_service"))
	})

	err := slack.Send(t.Context(), "a < b")
	assert.ErrorContains(t, err, "status 404: no_service")
}

func TestSlackHidesURL(t *testing.T) {
	slack, server := newTestSlack(t, nil)

	server.Close()

	err := slack.Send(t.Context(), "hello")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "SECRET")
}
