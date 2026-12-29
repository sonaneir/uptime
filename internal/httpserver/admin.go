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
}

// adminHandler serves the pages where the owner manages the monitors.
type adminHandler struct {
	store        AdminStore
	passwordHash string
	checking     chan struct{} // holds a value while a password is being checked
}

func newAdminHandler(store AdminStore, passwordHash string) *adminHandler {
	return &adminHandler{store: store, passwordHash: passwordHash, checking: make(chan struct{}, 1)}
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

	r.Group(func(r chi.Router) {
		r.Use(h.requireSession)
		r.Get("/", h.monitors)
		r.Post("/logout", h.logout)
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
	writePage(w, r, http.StatusOK, "login.html", "")
}

func (h *adminHandler) login(w http.ResponseWriter, r *http.Request) {
	// A check is slow on purpose. One at a time, they cannot take the whole processor from the monitoring.
	select {
	case h.checking <- struct{}{}:
	default:
		writePage(w, r, http.StatusTooManyRequests, "login.html", "Too many attempts. Try again in a moment.")
		return
	}
	ok := auth.CheckPassword(h.passwordHash, r.PostFormValue("password"))
	<-h.checking

	if !ok {
		slog.WarnContext(r.Context(), "wrong admin password")
		writePage(w, r, http.StatusUnauthorized, "login.html", "Wrong password.")
		return
	}

	session := auth.NewSession()
	if err := h.store.CreateSession(r.Context(), auth.HashSession(session, h.passwordHash), time.Now().Add(sessionTTL)); err != nil {
		writePageError(w, r, err)
		return
	}

	setSessionCookie(w, r, session, int(sessionTTL.Seconds()))
	http.Redirect(w, r, adminPath, http.StatusSeeOther)
}

func (h *adminHandler) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		if err := h.store.DeleteSession(r.Context(), auth.HashSession(cookie.Value, h.passwordHash)); err != nil {
			writePageError(w, r, err)
			return
		}
	}

	setSessionCookie(w, r, "", -1)
	http.Redirect(w, r, loginPath, http.StatusSeeOther)
}

// setSessionCookie saves the session in the browser. A negative maxAge deletes it.
func setSessionCookie(w http.ResponseWriter, r *http.Request, session string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    session,
		Path:     adminPath,
		MaxAge:   maxAge,
		HttpOnly: true, // scripts cannot read it
		SameSite: http.SameSiteLaxMode,
		// Behind a proxy the connection to us is plain HTTP, and the header tells what the browser uses.
		Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
	})
}

// adminMonitor is one row of the list.
type adminMonitor struct {
	Name    string
	Type    monitor.Type
	Target  string
	Every   string
	Enabled bool
}

func (h *adminHandler) monitors(w http.ResponseWriter, r *http.Request) {
	monitors, err := h.store.ListAllMonitors(r.Context())
	if err != nil {
		writePageError(w, r, err)
		return
	}

	rows := make([]adminMonitor, 0, len(monitors))
	for _, m := range monitors {
		rows = append(rows, adminMonitor{
			Name: m.Name, Type: m.Type, Target: m.Target, Every: intervalText(m.Interval), Enabled: m.Enabled,
		})
	}

	writePage(w, r, http.StatusOK, "admin.html", rows)
}

// intervalText writes 1m0s as 1m and 12h0m0s as 12h.
func intervalText(d time.Duration) string {
	text := d.String()
	if d%time.Minute == 0 {
		text = text[:len(text)-len("0s")]
	}
	if d%time.Hour == 0 {
		text = text[:len(text)-len("0m")]
	}

	return text
}
