package httpserver

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/sonaneir/uptime/internal/monitor"
	"github.com/sonaneir/uptime/internal/storage"
	"github.com/sonaneir/uptime/internal/testdb"
)

const adminPassword = "correct horse"

// browser keeps cookies between requests, as a real one does.
type browser struct {
	t       *testing.T
	handler http.Handler
	cookies map[string]*http.Cookie
}

// newAdmin returns a browser that has not signed in yet, and the store of the service.
func newAdmin(t *testing.T, changed func()) (*browser, *storage.Store) {
	t.Helper()

	dsn := testdb.New(t)
	require.NoError(t, storage.Migrate(t.Context(), dsn))
	store, err := storage.New(t.Context(), dsn)
	require.NoError(t, err)
	t.Cleanup(store.Close)

	// The lowest cost keeps the tests fast.
	hash, err := bcrypt.GenerateFromPassword([]byte(adminPassword), bcrypt.MinCost)
	require.NoError(t, err)

	return &browser{t: t, handler: NewHandler(store, string(hash), changed), cookies: map[string]*http.Cookie{}}, store
}

func (b *browser) send(method, path string, form url.Values, headers ...string) *httptest.ResponseRecorder {
	b.t.Helper()

	req := httptest.NewRequestWithContext(b.t.Context(), method, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	for _, c := range b.cookies {
		req.AddCookie(c)
	}

	rec := httptest.NewRecorder()
	b.handler.ServeHTTP(rec, req)

	for _, c := range rec.Result().Cookies() {
		if c.MaxAge < 0 {
			delete(b.cookies, c.Name)
		} else {
			b.cookies[c.Name] = c
		}
	}

	return rec
}

func (b *browser) signIn() {
	b.t.Helper()

	rec := b.send(http.MethodPost, loginPath, url.Values{"password": {adminPassword}})
	require.Equal(b.t, http.StatusSeeOther, rec.Code)
	require.Equal(b.t, adminPath, rec.Header().Get("Location"))
}

func TestAdminSession(t *testing.T) {
	b, store := newAdmin(t, nil)
	_, err := store.CreateMonitor(t.Context(), monitor.Monitor{
		Name: "<b>site</b>", Type: monitor.TypeHTTP, Target: "https://example.com", Interval: time.Minute,
		Timeout: time.Second, FailureThreshold: 1, RecoveryThreshold: 1, Enabled: true,
	})
	require.NoError(t, err)

	rec := b.send(http.MethodGet, adminPath, nil)
	assert.Equal(t, http.StatusSeeOther, rec.Code, "without a session")
	assert.Equal(t, loginPath, rec.Header().Get("Location"))
	assert.NotContains(t, rec.Body.String(), "example.com")

	rec = b.send(http.MethodPost, loginPath, url.Values{"password": {"wrong horse"}})
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Contains(t, rec.Body.String(), "Wrong password.")
	assert.Empty(t, b.cookies)

	b.signIn()
	rec = b.send(http.MethodGet, adminPath, nil)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "https://example.com")
	assert.Contains(t, rec.Body.String(), "every 1m<")
	assert.Contains(t, rec.Body.String(), "&lt;b&gt;site")
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Equal(t, pagePolicy, rec.Header().Get("Content-Security-Policy"))

	// A copy of the cookie must not work after signing out.
	stolen := b.cookies[sessionCookie]
	assert.Equal(t, http.StatusSeeOther, b.send(http.MethodPost, adminPath+"/logout", nil).Code)
	assert.Empty(t, b.cookies)
	b.cookies[sessionCookie] = stolen
	assert.Equal(t, http.StatusSeeOther, b.send(http.MethodGet, adminPath, nil).Code)
}

func TestAdminSessionCookie(t *testing.T) {
	b, _ := newAdmin(t, nil)

	b.signIn()
	cookie := b.cookies[sessionCookie]
	assert.True(t, cookie.HttpOnly)
	assert.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
	assert.False(t, cookie.Secure, "plain HTTP, for example through an SSH tunnel")

	b.send(http.MethodPost, loginPath, url.Values{"password": {adminPassword}}, "X-Forwarded-Proto", "https")
	assert.True(t, b.cookies[sessionCookie].Secure)
}

func TestAdminRejectsOtherSites(t *testing.T) {
	b, _ := newAdmin(t, nil)
	b.signIn()

	for _, headers := range [][]string{
		{"Sec-Fetch-Site", "cross-site"},
		{"Sec-Fetch-Site", "same-site"},
		{"Origin", "https://evil.example"},
	} {
		rec := b.send(http.MethodPost, adminPath+"/logout", nil, headers...)
		assert.Equal(t, http.StatusForbidden, rec.Code, "%v", headers)
	}
	assert.Equal(t, http.StatusOK, b.send(http.MethodGet, adminPath, nil).Code, "the session must survive")

	rec := b.send(http.MethodPost, adminPath+"/logout", nil, "Sec-Fetch-Site", "same-origin")
	assert.Equal(t, http.StatusSeeOther, rec.Code)
}

func TestAdminChecksOnePasswordAtATime(t *testing.T) {
	h := newAdminHandler(nil, "")
	h.checking <- struct{}{}

	rec := httptest.NewRecorder()
	h.login(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, loginPath, nil))
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
}

func TestAdminIsOffWithoutPassword(t *testing.T) {
	assert.Equal(t, http.StatusNotFound, get(t, NewHandler(&fakeStatuses{}, "", nil), loginPath).Code)
}

func TestIntervalText(t *testing.T) {
	for d, want := range map[time.Duration]string{
		30 * time.Second: "30s", 90 * time.Second: "1m30s", 10 * time.Minute: "10m", 12 * time.Hour: "12h", 90 * time.Minute: "1h30m",
	} {
		assert.Equal(t, want, intervalText(d))
	}
}
