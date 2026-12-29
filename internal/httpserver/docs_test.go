package httpserver

import (
	"net/http"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDocs(t *testing.T) {
	handler := NewHandler(nil, Admin{}, nil)

	page := get(t, handler, "/docs")
	require.Equal(t, http.StatusOK, page.Code)
	assert.Equal(t, docsPolicy, page.Header().Get("Content-Security-Policy"))

	assets := regexp.MustCompile(`(?:src|href)="([^"]+)"`).FindAllStringSubmatch(page.Body.String(), -1)
	require.Len(t, assets, 4)
	for _, asset := range assets {
		assert.Regexp(t, "^/static/", asset[1])
		assert.Equal(t, http.StatusOK, get(t, handler, asset[1]).Code, asset[1])
	}

	// The script of the page loads the description from this address.
	assert.Contains(t, get(t, handler, "/static/docs.js").Body.String(), `"/openapi.yaml"`)

	spec := get(t, handler, "/openapi.yaml")
	require.Equal(t, http.StatusOK, spec.Code)
	assert.Equal(t, "application/yaml", spec.Header().Get("Content-Type"))
	assert.Contains(t, spec.Body.String(), "openapi: 3.1.0")
}
