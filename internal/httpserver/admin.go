package httpserver

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/sonaneir/uptime/internal/auth"
	"github.com/sonaneir/uptime/internal/monitor"
)

const (
	adminPath     = "/admin"
	loginPath     = adminPath + "/login"
	sessionCookie = "uptime_session"
	sessionTTL    = 7 * 24 * time.Hour
	maxFormSize   = 64 << 10
)

// SessionStore keeps the sessions of signed-in browsers.
type SessionStore interface {
	CreateSession(ctx context.Context, hash []byte, expiresAt time.Time) error
	SessionActive(ctx context.Context, hash []byte) (bool, error)
	DeleteSession(ctx context.Context, hash []byte) error
}

// AdminStore is what the admin pages need from the database.
type AdminStore interface {
	SessionStore
	MonitorStore
	HistoryStore
	MaintenanceStore
	EndMaintenanceWindow(ctx context.Context, id int64, now time.Time) error
	MonitorStates(ctx context.Context, now time.Time) (map[int64]monitor.State, error)
	ResponsePeriods(ctx context.Context, monitorID int64, from, to time.Time, length time.Duration) ([]monitor.ResponsePeriod, error)
}

// Admin says how the owner signs in to the admin pages.
type Admin struct {
	PasswordHash string // the pages are off without it

	// GitHub is nil when only the password is used.
	GitHub       GitHub
	GitHubUserID int64
}

// adminHandler serves the pages where the owner manages the monitors.
type adminHandler struct {
	store        AdminStore
	status       *statusHandler
	passwordHash string
	github       GitHub
	githubUserID int64
	changed      func()
	checking     chan struct{} // holds a value while a password is being checked
}

func newAdminHandler(store AdminStore, status *statusHandler, admin Admin, changed func()) *adminHandler {
	return &adminHandler{
		store: store, status: status, changed: changed, checking: make(chan struct{}, 1),
		passwordHash: admin.PasswordHash, github: admin.GitHub, githubUserID: admin.GitHubUserID,
	}
}

func (h *adminHandler) routes(r chi.Router) {
	// Another site must not be able to send a form on behalf of the owner.
	r.Use(http.NewCrossOriginProtection().Handler)
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			r.Body = http.MaxBytesReader(w, r.Body, maxFormSize)
			next.ServeHTTP(w, r)
		})
	})

	r.Get("/login", h.loginPage)
	r.Post("/login", h.login)
	if h.github != nil {
		r.Get("/login/github", h.startGitHub)
		r.Get("/login/github/callback", h.finishGitHub)
	}

	r.Group(func(r chi.Router) {
		r.Use(h.requireSession)
		r.Get("/", h.monitors)
		r.Post("/logout", h.logout)
		r.Get("/incidents", h.incidents)
		r.Get("/maintenance", h.maintenance)
		r.Post("/maintenance", h.createWindow)
		r.Get("/maintenance/new", h.newWindow)
		r.Post("/maintenance/{id}/end", h.endWindow)
		r.Post("/maintenance/{id}/delete", h.deleteWindow)
		r.Get("/monitors/new", h.newMonitor)
		r.Post("/monitors", h.createMonitor)
		r.Get("/monitors/{id}", h.withMonitor(h.showMonitor))
		r.Get("/monitors/{id}/edit", h.withMonitor(h.editMonitor))
		r.Post("/monitors/{id}", h.withMonitor(h.updateMonitor))
		r.Post("/monitors/{id}/enabled", h.withMonitor(h.enableMonitor))
		r.Get("/monitors/{id}/delete", h.withMonitor(h.confirmDelete))
		r.Post("/monitors/{id}/delete", h.withMonitor(h.deleteMonitor))
	})
}

// requireSession sends a browser without an active session to the login page.
func (h *adminHandler) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		active, err := h.signedIn(r)
		if err != nil {
			writePageError(w, r, err)
			return
		}

		if !active {
			// HTMX would put the login page inside the list, so it is told to open the page instead.
			if r.Header.Get("HX-Request") != "" {
				w.Header().Set("HX-Redirect", loginPath)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}

			http.Redirect(w, r, loginPath, http.StatusSeeOther)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (h *adminHandler) signedIn(r *http.Request) (bool, error) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return false, nil //nolint:nilerr // the only error is a missing cookie
	}

	return h.store.SessionActive(r.Context(), auth.HashSession(cookie.Value, h.passwordHash))
}

func (h *adminHandler) loginPage(w http.ResponseWriter, r *http.Request) {
	h.writeLogin(w, r, http.StatusOK, "")
}

func (h *adminHandler) writeLogin(w http.ResponseWriter, r *http.Request, status int, message string) {
	writePage(w, r, status, "login.html", struct {
		Error  string
		GitHub bool
	}{message, h.github != nil})
}

func (h *adminHandler) login(w http.ResponseWriter, r *http.Request) {
	// A check is slow on purpose. One at a time, they cannot take the whole processor from the monitoring.
	select {
	case h.checking <- struct{}{}:
	default:
		h.writeLogin(w, r, http.StatusTooManyRequests, "Too many attempts. Try again in a moment.")
		return
	}
	ok := auth.CheckPassword(h.passwordHash, r.PostFormValue("password"))
	<-h.checking

	if !ok {
		slog.WarnContext(r.Context(), "wrong admin password")
		h.writeLogin(w, r, http.StatusUnauthorized, "Wrong password.")
		return
	}

	h.startSession(w, r)
}

// startSession signs the browser in.
func (h *adminHandler) startSession(w http.ResponseWriter, r *http.Request) {
	session := auth.NewSession()
	if err := h.store.CreateSession(r.Context(), auth.HashSession(session, h.passwordHash), time.Now().Add(sessionTTL)); err != nil {
		writePageError(w, r, err)
		return
	}

	setCookie(w, r, sessionCookie, adminPath, session, int(sessionTTL.Seconds()))
	http.Redirect(w, r, adminPath, http.StatusSeeOther)
}

func (h *adminHandler) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		if err := h.store.DeleteSession(r.Context(), auth.HashSession(cookie.Value, h.passwordHash)); err != nil {
			writePageError(w, r, err)
			return
		}
	}

	setCookie(w, r, sessionCookie, adminPath, "", -1)
	http.Redirect(w, r, loginPath, http.StatusSeeOther)
}

// setCookie saves a secret value in the browser. A negative maxAge deletes it.
func setCookie(w http.ResponseWriter, r *http.Request, name, path, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     path,
		MaxAge:   maxAge,
		HttpOnly: true, // scripts cannot read it
		SameSite: http.SameSiteLaxMode,
		// Behind a proxy the connection to us is plain HTTP, and the header tells what the browser uses.
		Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
	})
}
