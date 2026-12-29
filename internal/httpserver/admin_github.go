package httpserver

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"golang.org/x/oauth2"
)

const (
	githubPath         = loginPath + "/github"
	githubCallbackPath = githubPath + "/callback"
	githubCookie       = "uptime_github"
	githubSignInTTL    = 10 * time.Minute // a code from GitHub lives as long
)

// GitHub is the part of the sign-in that happens at GitHub.
type GitHub interface {
	SignInURL(state, verifier string) string
	UserID(ctx context.Context, code, verifier string) (int64, error)
}

// startGitHub sends the browser to GitHub. The cookie remembers that this browser started the sign-in.
func (h *adminHandler) startGitHub(w http.ResponseWriter, r *http.Request) {
	state, verifier := rand.Text(), oauth2.GenerateVerifier()

	setCookie(w, r, githubCookie, githubPath, state+"."+verifier, int(githubSignInTTL.Seconds()))
	http.Redirect(w, r, h.github.SignInURL(state, verifier), http.StatusSeeOther)
}

// finishGitHub handles the browser that comes back from GitHub.
func (h *adminHandler) finishGitHub(w http.ResponseWriter, r *http.Request) {
	var state, verifier string
	if cookie, err := r.Cookie(githubCookie); err == nil {
		state, verifier, _ = strings.Cut(cookie.Value, ".")
	}
	setCookie(w, r, githubCookie, githubPath, "", -1) // it works only once

	query := r.URL.Query()
	if state == "" || subtle.ConstantTimeCompare([]byte(state), []byte(query.Get("state"))) != 1 {
		h.writeLogin(w, r, http.StatusBadRequest, "The sign-in expired or was started in another browser. Try again.")
		return
	}

	if query.Get("error") == "access_denied" {
		h.writeLogin(w, r, http.StatusUnauthorized, "The sign-in with GitHub was cancelled.")
		return
	}

	id, err := h.github.UserID(r.Context(), query.Get("code"), verifier)
	if err != nil {
		slog.ErrorContext(r.Context(), "sign-in with GitHub failed", "reason", query.Get("error"), "error", err)
		h.writeLogin(w, r, http.StatusBadGateway, "The sign-in with GitHub failed. Try again or use the password.")
		return
	}

	if id != h.githubUserID {
		slog.WarnContext(r.Context(), "sign-in with a foreign GitHub account", "id", id)
		h.writeLogin(w, r, http.StatusForbidden, "This GitHub account has no access.")
		return
	}

	h.startSession(w, r)
}
