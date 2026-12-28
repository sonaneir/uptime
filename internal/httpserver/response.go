package httpserver

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// writeJSON sends body as JSON. It encodes the body first, so a failure can still become a 500.
func writeJSON(w http.ResponseWriter, status int, body any) {
	data, err := json.Marshal(body)
	if err != nil {
		slog.Error("encode response", "error", err)
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if _, err := w.Write(data); err != nil {
		slog.Warn("write response", "error", err)
	}
}

// writeError sends an error in the format that all endpoints share.
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
