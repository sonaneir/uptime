package httpserver

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"slices"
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

// writePage sends a page with this status. It renders the page first, so a failure can still become a 500.
func writePage(w http.ResponseWriter, r *http.Request, status int, name string, data any) {
	var page bytes.Buffer
	if err := templates.ExecuteTemplate(&page, name, data); err != nil {
		writePageError(w, r, err)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if w.Header().Get("Content-Security-Policy") == "" {
		w.Header().Set("Content-Security-Policy", pagePolicy)
	}
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", "no-cache")
	}
	w.WriteHeader(status)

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
	Level     string // CSS class
	Summary   string
	Detail    string
	Cards     []statusCard
	UpdatedAt time.Time
}

type statusCard struct {
	Name   string
	Level  string // CSS class
	State  string
	Uptime string
	Note   string
	Days   []statusCell
}

type statusCell struct {
	Level string
	Title string
}

func (h *statusHandler) page(w http.ResponseWriter, r *http.Request) {
	statuses, updatedAt, err := h.current(r.Context())
	if err != nil {
		writePageError(w, r, err)
		return
	}

	writePage(w, r, http.StatusOK, "status.html", newStatusPage(statuses, updatedAt))
}

func newStatusPage(statuses []monitor.Status, now time.Time) statusPage {
	page := statusPage{UpdatedAt: now.UTC(), Cards: make([]statusCard, 0, len(statuses))}
	page.Level, page.Summary, page.Detail = summary(statuses)

	// The statuses are shared between requests, so a copy is sorted. The sort keeps the order inside a group.
	sorted := slices.Clone(statuses)
	slices.SortStableFunc(sorted, func(a, b monitor.Status) int { return urgency(a.State) - urgency(b.State) })

	for _, s := range sorted {
		page.Cards = append(page.Cards, newStatusCard(s, now))
	}

	return page
}

// urgency puts the services that need attention first.
func urgency(s monitor.State) int {
	switch s {
	case monitor.StateDown:
		return 0
	case monitor.StateMaintenance:
		return 1
	default:
		return 2
	}
}

// summary leaves out services without data: nobody knows yet whether they are up.
func summary(statuses []monitor.Status) (level, text, detail string) {
	count := make(map[monitor.State]int)
	for _, s := range statuses {
		count[s.State]++
	}

	up, down, planned := count[monitor.StateUp], count[monitor.StateDown], count[monitor.StateMaintenance]
	detail = fmt.Sprintf("%d of %d services are up", up, up+down+planned)

	switch {
	case down == 1:
		return "down", "1 service is down", detail
	case down > 1:
		return "down", fmt.Sprintf("%d services are down", down), detail
	case planned > 0:
		return "maintenance", "Planned maintenance", detail
	case up > 0:
		return "up", "All services are up", ""
	default:
		return "unknown", "No data yet", ""
	}
}

func newStatusCard(s monitor.Status, now time.Time) statusCard {
	card := statusCard{Name: s.Name, Uptime: uptimeText(s.Total()), Note: "uptime in 30 days"}
	card.Level, card.State = stateText(s.State)

	switch s.State {
	case monitor.StateDown:
		card.Note = "down for " + monitor.DurationText(now.Sub(s.Since))
	case monitor.StateMaintenance:
		card.Note = "until " + untilText(s.Until, now)
	case monitor.StateUnknown:
		card.Note = "waiting for the first check"
	}

	for _, d := range s.Days {
		card.Days = append(card.Days, statusCell{
			Level: dayLevel(d),
			Title: d.Date.Format("2 Jan 2006") + ": " + uptimeText(d),
		})
	}

	return card
}

// stateText returns the CSS class and the word for a state.
func stateText(s monitor.State) (level, text string) {
	switch s {
	case monitor.StateUp:
		return "up", "Up"
	case monitor.StateDown:
		return "down", "Down"
	case monitor.StateMaintenance:
		return "maintenance", "Maintenance"
	default:
		return "unknown", "No data"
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
		return "No data"
	}

	return fmt.Sprintf("%.4g%%", uptime)
}

// untilText leaves out the date when it is today, so the text fits into one line of a narrow card.
func untilText(until, now time.Time) string {
	if until.UTC().Format(time.DateOnly) == now.UTC().Format(time.DateOnly) {
		return until.UTC().Format("15:04 UTC")
	}

	return until.UTC().Format("2 Jan, 15:04 UTC")
}
