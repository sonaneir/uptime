package httpserver

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const ownerID = 42

// fakeGitHub knows one code for every account.
type fakeGitHub struct {
	verifier string
}

func (f *fakeGitHub) SignInURL(state, verifier string) string {
	f.verifier = verifier
	return "https://github.example/authorize?state=" + url.QueryEscape(state)
}

func (f *fakeGitHub) UserID(_ context.Context, code, verifier string) (int64, error) {
	if verifier != f.verifier {
		return 0, errors.New("wrong verifier")
	}

	switch code {
	case "owner":
		return ownerID, nil
	case "stranger":
		return ownerID + 1, nil
	default:
		return 0, errors.New("SECRET details")
	}
}

// startGitHub presses the button and returns the state that GitHub sends back.
func (b *browser) startGitHub() string {
	b.t.Helper()

	rec := b.send(http.MethodGet, githubPath, nil)
	require.Equal(b.t, http.StatusSeeOther, rec.Code)
	location, err := url.Parse(rec.Header().Get("Location"))
	require.NoError(b.t, err)
	require.Equal(b.t, "github.example", location.Host)

	return location.Query().Get("state")
}

func callback(state, key, value string) string {
	return githubCallbackPath + "?" + url.Values{"state": {state}, key: {value}}.Encode()
}

func TestGitHubSignIn(t *testing.T) {
	b, _ := newAdmin(t, nil)
	assert.Contains(t, b.send(http.MethodGet, loginPath, nil).Body.String(), githubPath)

	state := b.startGitHub()
	cookie := b.cookies[githubCookie]
	assert.True(t, cookie.HttpOnly)
	assert.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
	assert.Equal(t, githubPath, cookie.Path)

	// The browser comes from another site, so this request must pass the protection of the forms.
	rec := b.send(http.MethodGet, callback(state, "code", "owner"), nil, "Sec-Fetch-Site", "cross-site")
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, adminPath, rec.Header().Get("Location"))
	assert.NotContains(t, b.cookies, githubCookie)
	assert.Equal(t, http.StatusOK, b.send(http.MethodGet, adminPath, nil).Code)
}

func TestGitHubSignInRefused(t *testing.T) {
	b, _ := newAdmin(t, nil)

	for _, tt := range []struct {
		name, key, value, message string
		status                    int
	}{
		{"another account", "code", "stranger", "has no access", http.StatusForbidden},
		{"cancelled", "error", "access_denied", "was cancelled", http.StatusUnauthorized},
		{"GitHub fails", "code", "broken", "use the password", http.StatusBadGateway},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := b.send(http.MethodGet, callback(b.startGitHub(), tt.key, tt.value), nil)

			assert.Equal(t, tt.status, rec.Code)
			assert.Contains(t, rec.Body.String(), tt.message)
			assert.NotContains(t, rec.Body.String(), "SECRET")
			assert.Empty(t, b.cookies)
		})
	}

	b.signIn() // the password still works
}

func TestGitHubSignInFromAnotherBrowser(t *testing.T) {
	b, _ := newAdmin(t, nil)

	state := b.startGitHub()
	cookie := b.cookies[githubCookie]

	delete(b.cookies, githubCookie)
	for _, s := range []string{state, ""} {
		assert.Equal(t, http.StatusBadRequest, b.send(http.MethodGet, callback(s, "code", "owner"), nil).Code, "no cookie")
	}

	for _, s := range []string{"wrong", ""} {
		b.cookies[githubCookie] = cookie
		assert.Equal(t, http.StatusBadRequest, b.send(http.MethodGet, callback(s, "code", "owner"), nil).Code, "state %q", s)
	}
	assert.Empty(t, b.cookies)
}

func TestGitHubIsOffWithoutSettings(t *testing.T) {
	handler := NewHandler(&fakeStatuses{}, Admin{PasswordHash: "hash"}, nil)

	assert.NotContains(t, get(t, handler, loginPath).Body.String(), "GitHub")
	assert.Equal(t, http.StatusNotFound, get(t, handler, githubPath).Code)
	assert.Equal(t, http.StatusNotFound, get(t, handler, githubCallbackPath).Code)
}
