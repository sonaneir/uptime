package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sonaneir/uptime/internal/auth"
	"github.com/sonaneir/uptime/internal/httpserver"
)

const (
	siteYAML = "monitors:\n  - {name: Site, type: http, target: 'https://example.com'}\n"
	dnsYAML  = "  - {name: DNS, type: dns, target: example.com}\n"
)

func TestApplyCommand(t *testing.T) {
	store := openStore(t, newConfig(t))
	token := auth.NewToken()
	require.NoError(t, store.CreateToken(t.Context(), "test", auth.HashToken(token)))

	server := httptest.NewServer(httpserver.NewHandler(store, httpserver.Admin{}, func() {}))
	defer server.Close()

	t.Setenv("UPTIME_URL", server.URL+"/")
	t.Setenv("UPTIME_TOKEN", token)
	path := filepath.Join(t.TempDir(), "monitors.yaml")

	// The steps run in order and share one database.
	steps := []struct {
		name, file, want string
	}{
		{"new monitors", siteYAML + dnsYAML, "created   Site\ncreated   DNS\n"},
		{"the same file again", siteYAML + dnsYAML, "no changes\n"},
		{"one changed and one removed", strings.Replace(siteYAML, "}", ", interval: 30s}", 1), "updated   Site\ndisabled  DNS\n"},
	}

	for _, s := range steps {
		require.NoError(t, os.WriteFile(path, []byte(s.file), 0o600))

		var out bytes.Buffer
		require.NoError(t, applyCommand(t.Context(), []string{"-f", path}, nil, &out), s.name)
		require.Equal(t, s.want, out.String(), s.name)
	}

	var out bytes.Buffer
	require.NoError(t, applyCommand(t.Context(), []string{"-f", "-"}, strings.NewReader(siteYAML+dnsYAML), &out))
	assert.Equal(t, "updated   Site\nupdated   DNS\n", out.String(), "the list must be read from the standard input")

	err := applyCommand(t.Context(), []string{"-f", path, "-token", "wrong"}, nil, io.Discard)
	require.ErrorContains(t, err, "401")
	assert.NotContains(t, err.Error(), "wrong", "the token must not be printed")
}

func TestApplyCommandBadAnswer(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		want    string
	}{
		{"redirect", func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				_, _ = io.WriteString(w, `{"monitors":[]}`)
				return
			}
			http.Redirect(w, r, "https://example.com/", http.StatusMovedPermanently)
		}, "redirects to https://example.com/"},
		{"not uptime", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "<html>") }, "check the address"},
		{"error without JSON", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) }, "502 Bad Gateway"},
		{"error of the service", func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, `{"error":"no monitors"}`, http.StatusBadRequest)
		}, "400 Bad Request: no monitors"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(tt.handler)
			defer server.Close()

			args := []string{"-f", "-", "-token", "secret", "-url", server.URL}
			err := applyCommand(t.Context(), args, strings.NewReader(siteYAML), io.Discard)
			assert.ErrorContains(t, err, tt.want)
		})
	}
}

func TestApplyCommandUsage(t *testing.T) {
	t.Setenv("UPTIME_TOKEN", "")

	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no file", nil, "usage"},
		{"extra argument", []string{"-f", "a.yaml", "b.yaml"}, "usage"},
		{"unknown flag", []string{"-file", "a.yaml"}, "-file"},
		{"no token", []string{"-f", "a.yaml"}, "UPTIME_TOKEN"},
		{"missing file", []string{"-f", filepath.Join(t.TempDir(), "a.yaml"), "-token", "secret"}, "no such file"},
		{"bad file", []string{"-f", "-", "-token", "secret"}, "no monitors"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := applyCommand(t.Context(), tt.args, strings.NewReader("monitors: []"), io.Discard)
			assert.ErrorContains(t, err, tt.want)
		})
	}

	var out bytes.Buffer
	require.NoError(t, applyCommand(t.Context(), []string{"-h"}, nil, &out))
	assert.Contains(t, out.String(), "usage")
}
