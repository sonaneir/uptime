package httpserver

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
)

//go:embed templates/*.html
var templateFiles embed.FS

//go:embed static/*
var staticFiles embed.FS

var templates = template.Must(template.New("").Funcs(template.FuncMap{"asset": assetURL}).
	ParseFS(templateFiles, "templates/*.html"))

// pagePolicy lets the browser load only our own files, so injected markup cannot run scripts.
const pagePolicy = "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; " +
	"base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// assetURL returns the address of a file from static. It changes with the content, so browsers can cache the file forever.
func assetURL(name string) (string, error) {
	data, err := staticFiles.ReadFile("static/" + name)
	if err != nil {
		return "", err
	}

	hash := sha256.Sum256(data)

	return fmt.Sprintf("/static/%s?v=%x", name, hash[:6]), nil
}

func handleStatic(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFileFS(w, r, staticFiles, r.URL.Path)
}

// writePage sends a page. It renders the page first, so a failure can still become a 500.
func writePage(w http.ResponseWriter, r *http.Request, name string, data any) {
	var page bytes.Buffer
	if err := templates.ExecuteTemplate(&page, name, data); err != nil {
		writePageError(w, r, err)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", pagePolicy)
	w.Header().Set("Cache-Control", "no-cache")

	if _, err := page.WriteTo(w); err != nil {
		slog.WarnContext(r.Context(), "write page", "error", err)
	}
}

// writePageError logs the cause and hides it from the visitor.
func writePageError(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "show page", "path", r.URL.Path, "error", err)
	http.Error(w, "The page is not available right now. Please try again later.", http.StatusInternalServerError)
}

// statusPage is the data of templates/status.html.
type statusPage struct {
	Summary   string
	Level     string // CSS class
	Monitors  []statusRow
	UpdatedAt time.Time
}

type statusRow struct {
	Name   string
	State  string
	Level  string
	Uptime string
	Days   []statusBar
}

type statusBar struct {
	Level string
	Title string
}

func (h *statusHandler) page(w http.ResponseWriter, r *http.Request) {
	statuses, updatedAt, err := h.current(r.Context())
	if err != nil {
		writePageError(w, r, err)
		return
	}

	writePage(w, r, "status.html", newStatusPage(statuses, updatedAt))
}

func newStatusPage(statuses []monitor.Status, updatedAt time.Time) statusPage {
	page := statusPage{UpdatedAt: updatedAt.UTC(), Monitors: make([]statusRow, 0, len(statuses))}
	count := make(map[monitor.State]int)

	for _, s := range statuses {
		count[s.State]++

		row := statusRow{Name: s.Name, Uptime: uptimeText(s.Total())}
		row.State, row.Level = stateView(s.State)
		for _, d := range s.Days {
			row.Days = append(row.Days, statusBar{
				Level: dayLevel(d),
				Title: d.Date.Format("2 Jan 2006") + ": " + uptimeText(d),
			})
		}
		page.Monitors = append(page.Monitors, row)
	}

	switch {
	case count[monitor.StateDown] > 0:
		page.Summary, page.Level = fmt.Sprintf("%d of %d services down", count[monitor.StateDown], len(statuses)), "bad"
	case count[monitor.StateMaintenance] > 0:
		page.Summary, page.Level = "Maintenance in progress", "maintenance"
	case count[monitor.StateUp] == 0:
		page.Summary, page.Level = "No data yet", "none"
	default:
		page.Summary, page.Level = "All systems operational", "good"
	}

	return page
}

func stateView(s monitor.State) (text, level string) {
	switch s {
	case monitor.StateUp:
		return "Operational", "good"
	case monitor.StateDown:
		return "Down", "bad"
	case monitor.StateMaintenance:
		return "Maintenance", "maintenance"
	default:
		return "No data", "none"
	}
}

func dayLevel(d monitor.Day) string {
	uptime, ok := d.Uptime()

	switch {
	case !ok:
		return "none"
	case uptime >= 99.5:
		return "good"
	case uptime >= 95:
		return "partial"
	default:
		return "bad"
	}
}

func uptimeText(d monitor.Day) string {
	uptime, ok := d.Uptime()
	if !ok {
		return "no data"
	}

	return fmt.Sprintf("%.4g%%", uptime)
}
