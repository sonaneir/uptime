package httpserver

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/sonaneir/uptime/internal/auth"
)

// TokenChecker knows which API tokens are active.
type TokenChecker interface {
	TokenActive(ctx context.Context, hash []byte) (bool, error)
}

// requireToken lets in only requests with an active API token.
func requireToken(tokens TokenChecker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok {
				writeError(w, http.StatusUnauthorized, "token is required")
				return
			}

			active, err := tokens.TokenActive(r.Context(), auth.HashToken(token))
			if err != nil {
				slog.ErrorContext(r.Context(), "check token", "error", err)
				writeError(w, http.StatusInternalServerError, "internal error")
				return
			}

			if !active {
				writeError(w, http.StatusUnauthorized, "token is inactive")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
