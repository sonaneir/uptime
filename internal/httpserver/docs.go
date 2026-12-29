package httpserver

import (
	"log/slog"
	"net/http"

	"github.com/sonaneir/uptime/api"
)

// docsPolicy is pagePolicy that also allows the icons inside the styles of Swagger UI.
const docsPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self' data:; " +
	"base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// handleOpenAPI sends the description of the API that this binary was built with.
func handleOpenAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/yaml")
	w.Header().Set("Cache-Control", "no-cache")

	if _, err := w.Write(api.OpenAPI); err != nil {
		slog.WarnContext(r.Context(), "write the API description", "error", err)
	}
}

// handleDocs shows the description as a page.
func handleDocs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Security-Policy", docsPolicy)
	writePage(w, r, http.StatusOK, "docs.html", nil)
}
