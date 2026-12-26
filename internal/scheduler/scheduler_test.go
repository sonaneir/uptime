package scheduler

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
)

func TestRunOrder(t *testing.T) {
	slow := monitor.Monitor{
		Name:     "slow",
		Interval: 25 * time.Second,
	}

	fast := monitor.Monitor{
		Name:     "fast",
		Interval: 10 * time.Second,
	}

	monitors := []monitor.Monitor{slow, fast}

	synctest.Test(t, func(t *testing.T) {
		jobs := make(chan monitor.Monitor)

		go New(monitors, jobs).Run(t.Context())

		<-jobs
		<-jobs

		consequence := []string{"fast", "fast", "slow", "fast"}

		for _, want := range consequence {
			got := (<-jobs).Name

			if got != want {
				t.Errorf("got: %q, want: %q", got, want)
			}
		}
	})
}

func TestRunStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		jobs := make(chan monitor.Monitor)
		done := make(chan struct{})
		dummy := monitor.Monitor{
			Name:     "dummy",
			Interval: 17 * time.Second,
		}

		go func() {
			New([]monitor.Monitor{dummy}, jobs).Run(ctx)
			close(done)
		}()

		synctest.Wait()
		cancel()
		<-done
	})
}
