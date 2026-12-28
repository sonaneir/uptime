package httpserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/sonaneir/uptime/internal/storage"
)

// maxBodySize is enough for thousands of monitors.
const maxBodySize = 1 << 20

// Limits of the numbers in a query.
const (
	defaultPageSize = 100
	maxPageSize     = 500
	maxID           = math.MaxInt64
)

// readJSON reads the request body into dst. When it returns false, the error is already sent.
func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodySize))
	// A typo in a field name must not silently become a default.
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}

	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid JSON: unexpected data after the object")
		return false
	}

	return true
}

// pathID returns the {id} from the path. When it returns false, the error is already sent.
func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "id must be a positive integer")
		return 0, false
	}

	return id, true
}

// queryPage returns the page from the query. When it returns false, the error is already sent.
func queryPage(w http.ResponseWriter, r *http.Request) (storage.Page, bool) {
	limit, ok := queryInt(w, r, "limit", defaultPageSize, maxPageSize)
	if !ok {
		return storage.Page{}, false
	}

	before, ok := queryInt(w, r, "before", 0, maxID)
	if !ok {
		return storage.Page{}, false
	}

	return storage.Page{Before: before, Limit: int(limit)}, true
}

// queryInt returns a number from 1 to highest from the query, or fallback when the parameter is missing.
// When it returns false, the error is already sent.
func queryInt(w http.ResponseWriter, r *http.Request, name string, fallback, highest int64) (int64, bool) {
	value := r.URL.Query().Get(name)
	if value == "" {
		return fallback, true
	}

	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n < 1 || n > highest {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("%s must be an integer from 1 to %d", name, highest))
		return 0, false
	}

	return n, true
}

// queryBool returns nil when the parameter is missing. When it returns false, the error is already sent.
func queryBool(w http.ResponseWriter, r *http.Request, name string) (*bool, bool) {
	switch r.URL.Query().Get(name) {
	case "":
		return nil, true
	case "true":
		value := true
		return &value, true
	case "false":
		value := false
		return &value, true
	default:
		writeError(w, http.StatusBadRequest, name+" must be true or false")
		return nil, false
	}
}
