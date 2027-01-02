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

func TestUpdate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := monitor.Monitor{ID: 1, Name: "a", Interval: 10 * time.Second}
		b := monitor.Monitor{ID: 2, Name: "b", Interval: 10 * time.Second}

		jobs := make(chan monitor.Monitor)
		s := New(nil, jobs)
		go s.Run(t.Context())

		start := time.Now()
		update := func(monitors ...monitor.Monitor) {
			if err := s.Update(t.Context(), monitors); err != nil {
				t.Fatal(err)
			}
		}
		expect := func(name string, after time.Duration) {
			t.Helper()

			got := <-jobs
			if at := time.Since(start); got.Name != name || at != after {
				t.Errorf("got %q after %s, want %q after %s", got.Name, at, name, after)
			}
		}

		update(a)
		expect("a", 0)

		time.Sleep(4 * time.Second)
		update(a, b)
		expect("b", 4*time.Second)
		expect("a", 10*time.Second) // the schedule of a did not move

		b.Name = "changed"
		update(a, b)
		expect("changed", 10*time.Second)

		// The scheduler waits for a free worker with a, and the update removes it.
		time.Sleep(10 * time.Second)
		synctest.Wait()
		update(b)
		expect("changed", 20*time.Second)
	})
}

func TestOnStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		jobs := make(chan monitor.Monitor)
		delays := make(chan time.Duration, 2)

		s := New([]monitor.Monitor{{ID: 1, Interval: 10 * time.Second}}, jobs)
		s.OnStart = func(delay time.Duration) { delays <- delay }
		go s.Run(t.Context())

		<-jobs
		got := <-delays
		if got != 0 {
			t.Errorf("delay = %q, want 0s", got)
		}

		time.Sleep(13 * time.Second)
		<-jobs
		got = <-delays
		if got != 3*time.Second {
			t.Errorf("delay = %q, want 3s", got)
		}
	})
}
