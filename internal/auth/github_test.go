package auth

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

// newFakeGitHub returns a client of a server that plays the part of GitHub.
// Like the real one, it answers 200 to a wrong code.
func newFakeGitHub(t *testing.T, status int, user string) *GitHub {
	t.Helper()

	var challenge string
	mux := http.NewServeMux()
	mux.HandleFunc("GET /authorize", func(_ http.ResponseWriter, r *http.Request) {
		challenge = r.URL.Query().Get("code_challenge")
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.PostFormValue("client_id") != "id" || r.PostFormValue("client_secret") != "SECRET" ||
			r.PostFormValue("code") != "good" ||
			oauth2.S256ChallengeFromVerifier(r.PostFormValue("code_verifier")) != challenge {
			_, _ = io.WriteString(w, `{"error": "bad_verification_code"}`)
			return
		}
		_, _ = io.WriteString(w, `{"access_token": "token", "token_type": "bearer"}`)
	})
	mux.HandleFunc("GET /user", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer token", r.Header.Get("Authorization"))
		w.WriteHeader(status)
		_, _ = io.WriteString(w, user)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	g := NewGitHub("id", "SECRET")
	g.oauth.Endpoint.AuthURL = server.URL + "/authorize"
	g.oauth.Endpoint.TokenURL = server.URL + "/token"
	g.userURL = server.URL + "/user"

	return g
}

// open visits the address, as the browser of the owner does.
func open(t *testing.T, address string) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
}

func TestGitHubUserID(t *testing.T) {
	g := newFakeGitHub(t, http.StatusOK, `{"id": 42, "login": "owner"}`)
	verifier := oauth2.GenerateVerifier()
	open(t, g.SignInURL("state", verifier))

	id, err := g.UserID(t.Context(), "good", verifier)
	require.NoError(t, err)
	assert.Equal(t, int64(42), id)

	_, err = g.UserID(t.Context(), "bad", verifier)
	require.ErrorContains(t, err, "bad_verification_code")
	assert.NotContains(t, err.Error(), "SECRET")

	_, err = g.UserID(t.Context(), "good", oauth2.GenerateVerifier())
	require.Error(t, err, "a stolen code is useless without the verifier")
}

func TestGitHubUserIDBadAnswer(t *testing.T) {
	for _, tt := range []struct {
		status int
		user   string
	}{
		{http.StatusUnauthorized, `{"id": 42}`},
		{http.StatusOK, `{}`},
		{http.StatusOK, `not JSON`},
	} {
		g := newFakeGitHub(t, tt.status, tt.user)
		verifier := oauth2.GenerateVerifier()
		open(t, g.SignInURL("state", verifier))

		id, err := g.UserID(t.Context(), "good", verifier)
		require.Error(t, err, "%d %s", tt.status, tt.user)
		assert.Zero(t, id)
	}
}

func TestGitHubSignInURL(t *testing.T) {
	address, err := url.Parse(NewGitHub("id", "SECRET").SignInURL("random state", "verifier"))
	require.NoError(t, err)

	assert.Equal(t, "github.com", address.Host)
	query := address.Query()
	assert.Equal(t, "id", query.Get("client_id"))
	assert.Equal(t, "random state", query.Get("state"))
	assert.Equal(t, "S256", query.Get("code_challenge_method"))
	assert.False(t, query.Has("scope"), "the app must not ask for any rights")
	assert.NotContains(t, address.String(), "SECRET")
	assert.NotContains(t, address.String(), "verifier")
}
