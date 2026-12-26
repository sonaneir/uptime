package scheduler

import (
	"container/heap"
	"testing"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
)

func TestQueueOrder(t *testing.T) {
	now := time.Now()
	q := &queue{}

	heap.Push(q, item{monitor: monitor.Monitor{Name: "c"}, next: now.Add(3 * time.Second)})
	heap.Push(q, item{monitor: monitor.Monitor{Name: "a"}, next: now.Add(1 * time.Second)})
	heap.Push(q, item{monitor: monitor.Monitor{Name: "b"}, next: now.Add(2 * time.Second)})

	for _, want := range []string{"a", "b", "c"} {
		if got := heap.Pop(q).(item).monitor.Name; got != want {
			t.Errorf("name = %q, want %q", got, want)
		}
	}
}
