package httpserver

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// requestTimeout limits the work on one request through its context.
const requestTimeout = 10 * time.Second

// Store is everything that the endpoints need from the database.
type Store interface {
	TokenChecker
	HistoryStore
	MaintenanceStore
	StatusStore
	AdminStore
}

// NewHandler returns the routes of the service. It calls changed after every change of the monitors.
// The admin pages are off when adminPasswordHash is empty.
func NewHandler(store Store, adminPasswordHash string, changed func()) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(requestTimeout))

	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "page not found")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	})

	r.Get("/health", handleHealth)

	monitors := monitorsHandler{store: store, changed: changed}
	history := historyHandler{store: store}
	maintenance := maintenanceHandler{store: store}
	status := &statusHandler{store: store}

	r.Get("/", status.page)
	r.Get("/static/{file}", handleStatic)

	if adminPasswordHash != "" {
		r.Route(adminPath, newAdminHandler(store, status, adminPasswordHash, changed).routes)
	}

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/status", status.get)

		r.Group(func(r chi.Router) {
			r.Use(requireToken(store))

			r.Route("/monitors", func(r chi.Router) {
				r.Get("/", monitors.list)
				r.Post("/", monitors.create)
				r.Put("/", monitors.apply)
				r.Get("/{id}", monitors.get)
				r.Delete("/{id}", monitors.delete)
				r.Put("/{id}", monitors.update)
				r.Get("/{id}/checks", history.checks)
			})

			r.Get("/incidents", history.incidents)

			r.Route("/maintenance-windows", func(r chi.Router) {
				r.Get("/", maintenance.list)
				r.Post("/", maintenance.create)
				r.Delete("/{id}", maintenance.delete)
			})
		})
	})

	return r
}

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
