package storage

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sonaneir/uptime/internal/monitor"
)

func TestSyncMonitors(t *testing.T) {
	store := newStore(t)

	site := monitor.Monitor{
		Name: "site", Type: monitor.TypeHTTP, Target: "https://example.com",
		Interval: time.Minute, Timeout: 10 * time.Second,
		FailureThreshold: 3, RecoveryThreshold: 2, ExpectedStatus: 204, Enabled: true,
	}
	cert := monitor.Monitor{
		Name: "cert", Type: monitor.TypeTLS, Target: "example.com:443",
		Interval: time.Hour, Timeout: 5 * time.Second,
		FailureThreshold: 1, RecoveryThreshold: 4, CertExpiryDays: 21, Enabled: true,
	}

	var changes Changes
	sync := func(monitors ...monitor.Monitor) []monitor.Monitor {
		var err error
		changes, err = store.SyncMonitors(t.Context(), monitors)
		require.NoError(t, err)

		got, err := store.ListMonitors(t.Context())
		require.NoError(t, err)

		return got
	}

	got := sync(site, cert)
	require.Len(t, got, 2)
	site.ID, cert.ID = got[0].ID, got[1].ID
	assert.Equal(t, []monitor.Monitor{site, cert}, got)
	assert.Equal(t, Changes{Created: []string{"site", "cert"}}, changes)

	// Every field of an existing monitor is updated, and the ID stays.
	changed := cert
	changed.Name, changed.ID = site.Name, site.ID
	assert.Equal(t, []monitor.Monitor{changed, cert}, sync(changed, cert))
	assert.Equal(t, Changes{Updated: []string{"site"}}, changes, "an equal monitor is not a change")

	assert.Equal(t, []monitor.Monitor{cert}, sync(cert), "a missing monitor must be disabled")
	assert.Equal(t, Changes{Disabled: []string{"site"}}, changes)
	assert.Equal(t, []monitor.Monitor{site, cert}, sync(site, cert), "a returned monitor must keep its ID")
	assert.Equal(t, Changes{Updated: []string{"site"}}, changes)

	// One invalid monitor cancels the whole change.
	broken := site
	broken.Type = "ftp"
	_, err := store.SyncMonitors(t.Context(), []monitor.Monitor{changed, broken})
	require.Error(t, err)
	got, err = store.ListMonitors(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []monitor.Monitor{site, cert}, got)
}
