package scheduler

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
)

func TestRunOrder(t *testing.T) {
	monitors := []monitor.Monitor{
		{Name: "slow", Interval: 25 * time.Second},
		{Name: "fast", Interval: 10 * time.Second},
	}

	synctest.Test(t, func(t *testing.T) {
		jobs := make(chan monitor.Monitor)
		go New(monitors, jobs).Run(t.Context())

		// Both monitors are due at the start, in any order.
		<-jobs
		<-jobs

		// Then at 10, 20, 25 and 30 seconds.
		for _, want := range []string{"fast", "fast", "slow", "fast"} {
			if got := (<-jobs).Name; got != want {
				t.Errorf("name = %q, want %q", got, want)
			}
		}
	})
}

func TestRunStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		jobs := make(chan monitor.Monitor)
		done := make(chan struct{})
		monitors := []monitor.Monitor{{Name: "site", Interval: time.Minute}}

		go func() {
			New(monitors, jobs).Run(ctx)
			close(done)
		}()

		// Nobody reads jobs, so the scheduler is blocked on sending.
		synctest.Wait()
		cancel()
		<-done
	})
}
