package incident

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sonaneir/uptime/internal/monitor"
	"github.com/sonaneir/uptime/internal/storage"
)

var start = time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

// fakeStore keeps checks in memory and writes incident changes to a log.
type fakeStore struct {
	checks []monitor.CheckResult
	open   bool
	log    []string
	err    error // returned by OpenIncident and ResolveIncident

	windowStart, windowEnd time.Time
}

func (f *fakeStore) MaintenanceEnd(_ context.Context, _ int64, from, to time.Time) (time.Time, error) {
	if f.windowStart.After(to) || !f.windowEnd.After(from) {
		return time.Time{}, nil
	}

	return f.windowEnd, nil
}

func (f *fakeStore) SaveCheck(_ context.Context, r monitor.CheckResult) error {
	f.checks = append(f.checks, r)
	return nil
}

func (f *fakeStore) RecentChecks(_ context.Context, _ int64, limit int) ([]monitor.CheckResult, error) {
	var recent []monitor.CheckResult
	for i := len(f.checks) - 1; i >= 0 && len(recent) < limit; i-- {
		recent = append(recent, f.checks[i])
	}

	return recent, nil
}

func (f *fakeStore) HasOpenIncident(context.Context, int64) (bool, error) {
	return f.open, nil
}

func (f *fakeStore) OpenIncident(_ context.Context, _ int64, startedAt time.Time, reason string) error {
	if f.err != nil {
		return f.err
	}

	if f.open {
		return storage.ErrIncidentOpen
	}
	f.open = true
	f.log = append(f.log, fmt.Sprintf("down at %d: %s", minute(startedAt), reason))

	return nil
}

func (f *fakeStore) ResolveIncident(_ context.Context, _ int64, resolvedAt time.Time) error {
	if f.err != nil {
		return f.err
	}

	if !f.open {
		return storage.ErrNoOpenIncident
	}
	f.open = false
	f.log = append(f.log, fmt.Sprintf("up at %d", minute(resolvedAt)))

	return nil
}

func minute(t time.Time) int {
	return int(t.Sub(start) / time.Minute)
}

// run sends one result per minute: "+" is a success, "-" is a failure and "R" restarts the service.
func run(t *testing.T, store *fakeStore, sequence string) {
	t.Helper()

	monitors := []monitor.Monitor{{ID: 1, Name: "site", FailureThreshold: 3, RecoveryThreshold: 2}}
	p, err := New(t.Context(), store, monitors)
	require.NoError(t, err)

	for _, step := range sequence {
		if step == 'R' {
			p, err = New(t.Context(), store, monitors)
			require.NoError(t, err)

			continue
		}

		r := monitor.CheckResult{
			MonitorID: 1,
			CheckedAt: start.Add(time.Duration(len(store.checks)) * time.Minute),
			Success:   step == '+',
		}
		if !r.Success {
			r.Reason = "timeout"
		}

		results := make(chan monitor.CheckResult, 1)
		results <- r
		close(results)
		p.Run(t.Context(), results)
	}
}

func TestProcessor(t *testing.T) {
	tests := []struct {
		name     string
		sequence string
		want     []string
	}{
		{"always up", "+++++", nil},
		{"too few failures", "+--+--+", nil},
		{"flapping", "+-+-+-+-", nil},
		{"opens at the first failure of the streak", "+-+---", []string{"down at 3: timeout"}},
		{"long outage opens one incident", "----------", []string{"down at 0: timeout"}},
		{"one success does not resolve", "---+-+-", []string{"down at 0: timeout"}},
		{"resolves at the first success of the streak", "---+-++", []string{"down at 0: timeout", "up at 5"}},
		{"second outage", "---++---", []string{"down at 0: timeout", "up at 3", "down at 5: timeout"}},
		{"restart before the incident", "+--R-", []string{"down at 1: timeout"}},
		{"restart during the outage", "---R--R-", []string{"down at 0: timeout"}},
		{"restart during the recovery", "---+R+", []string{"down at 0: timeout", "up at 3"}},
		{"restart after the recovery", "---++R--", []string{"down at 0: timeout", "up at 3"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{}
			run(t, store, tt.sequence)

			assert.Equal(t, tt.want, store.log)
		})
	}
}

func TestProcessorMaintenance(t *testing.T) {
	// The window lasts from minute 3 to minute 6, a check at minute 6 is already outside.
	tests := []struct {
		name     string
		sequence string
		want     []string
	}{
		{"outage inside the window", "+++---+++", nil},
		{"outage across the end", "+++----", []string{"down at 6: timeout"}},
		{"too few failures inside the window", "+++++---", []string{"down at 6: timeout"}},
		{"last failure of the streak is inside", "+------", []string{"down at 6: timeout"}},
		{"outage before the window", "---++++", []string{"down at 0: timeout", "up at 3"}},
		{"outage after the window", "++++++---", []string{"down at 6: timeout"}},
		{"later outage after the window", "+++++++---", []string{"down at 7: timeout"}},
		{"restart inside the window", "+++--R--", []string{"down at 6: timeout"}},
		{"restart after the window", "+++---R-", []string{"down at 6: timeout"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{windowStart: start.Add(3 * time.Minute), windowEnd: start.Add(6 * time.Minute)}
			run(t, store, tt.sequence)

			assert.Equal(t, tt.want, store.log)
		})
	}
}

func TestProcessorRetriesAfterDatabaseError(t *testing.T) {
	store := &fakeStore{err: errors.New("database is down")}
	monitors := []monitor.Monitor{{ID: 1, FailureThreshold: 2, RecoveryThreshold: 1}}
	p, err := New(t.Context(), store, monitors)
	require.NoError(t, err)

	failure := monitor.CheckResult{MonitorID: 1, CheckedAt: start, Reason: "timeout"}
	require.NoError(t, p.handle(t.Context(), failure))
	require.ErrorIs(t, p.handle(t.Context(), failure), store.err)

	store.err = nil
	require.NoError(t, p.handle(t.Context(), failure))
	assert.Equal(t, []string{"down at 0: timeout"}, store.log)
}

func TestProcessorUpdate(t *testing.T) {
	store := &fakeStore{}
	site := monitor.Monitor{ID: 1, Name: "site", FailureThreshold: 3, RecoveryThreshold: 2}
	p, err := New(t.Context(), store, []monitor.Monitor{site})
	require.NoError(t, err)

	results := make(chan monitor.CheckResult)
	done := make(chan struct{})
	go func() {
		p.Run(t.Context(), results)
		close(done)
	}()

	fail := func(id int64, minute int) {
		results <- monitor.CheckResult{MonitorID: id, CheckedAt: start.Add(time.Duration(minute) * time.Minute), Reason: "timeout"}
	}

	fail(1, 0)
	// The new threshold applies at once, and the first failure still counts.
	site.FailureThreshold = 2
	require.NoError(t, p.Update(t.Context(), []monitor.Monitor{site, {ID: 2, FailureThreshold: 9, RecoveryThreshold: 1}}))
	fail(1, 1)

	require.NoError(t, p.Update(t.Context(), nil))
	fail(1, 2)
	close(results)
	<-done

	assert.Equal(t, []string{"down at 0: timeout"}, store.log)
	assert.Len(t, store.checks, 2, "a check of a removed monitor must be ignored")
}
