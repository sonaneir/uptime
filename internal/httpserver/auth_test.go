package httpserver

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sonaneir/uptime/internal/auth"
)

type fakeTokens struct {
	err error
}

func (f fakeTokens) TokenActive(_ context.Context, hash []byte) (bool, error) {
	if f.err != nil {
		return false, f.err
	}

	want := auth.HashToken("good")

	if bytes.Equal(hash, want) {
		return true, nil
	}

	return false, nil
}

func TestRequireToken(t *testing.T) {
	tests := []struct {
		name   string
		header string
		err    error
		status int
		called bool
	}{
		{"no header", "", nil, http.StatusUnauthorized, false},
		{"invalid token", "Bearer bad", nil, http.StatusUnauthorized, false},
		{"valid token", "Bearer good", nil, http.StatusOK, true},
		{"database error", "Bearer good", errors.New("database is down"), http.StatusInternalServerError, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
			})

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/token", nil)
			rec := httptest.NewRecorder()

			req.Header.Set("Authorization", tt.header)

			requireToken(fakeTokens{err: tt.err})(next).ServeHTTP(rec, req)

			if tt.called != called {
				t.Errorf("called = %t, want = %t", called, tt.called)
			}

			if rec.Code != tt.status {
				t.Errorf("code = %d, want = %d", rec.Code, tt.status)
			}
		})
	}
}
