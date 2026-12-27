package notify

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testToken = "123:SECRET"

func newTestTelegram(t *testing.T, handler http.HandlerFunc) (*Telegram, *httptest.Server) {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	telegram := NewTelegram(testToken, "42")
	telegram.baseURL = server.URL

	return telegram, server
}

func TestTelegramSend(t *testing.T) {
	var path string
	var body map[string]string

	telegram, _ := newTestTelegram(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		_, _ = w.Write([]byte(`{"ok":true}`))
	})

	require.NoError(t, telegram.Send(t.Context(), "hello"))
	assert.Equal(t, "/bot123:SECRET/sendMessage", path)
	assert.Equal(t, map[string]string{"chat_id": "42", "text": "hello"}, body)
}

func TestTelegramErrors(t *testing.T) {
	t.Run("rejected", func(t *testing.T) {
		telegram, _ := newTestTelegram(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"ok":false,"description":"chat not found"}`))
		})

		assert.ErrorContains(t, telegram.Send(t.Context(), "hello"), "status 400: chat not found")
	})

	t.Run("not JSON", func(t *testing.T) {
		telegram, _ := newTestTelegram(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadGateway)
		})

		assert.ErrorContains(t, telegram.Send(t.Context(), "hello"), "status 502")
	})
}

func TestTelegramHidesToken(t *testing.T) {
	telegram, server := newTestTelegram(t, nil)
	server.Close()

	err := telegram.Send(t.Context(), "hello")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "SECRET")

	telegram.token = "SECRET\n"
	err = telegram.Send(t.Context(), "hello")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "SECRET")
}
