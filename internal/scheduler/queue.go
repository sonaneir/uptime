package scheduler

import (
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
)

// item is a monitor and the time of its next check.
type item struct {
	monitor monitor.Monitor
	next    time.Time
}

// queue implements heap.Interface with the earliest check on top.
type queue []item

func (q queue) Len() int           { return len(q) }
func (q queue) Less(i, j int) bool { return q[i].next.Before(q[j].next) }
func (q queue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }

// Push and Pop are called by container/heap; use heap.Push and heap.Pop instead.
func (q *queue) Push(x any) {
	*q = append(*q, x.(item))
}

func (q *queue) Pop() any {
	old := *q
	last := old[len(old)-1]
	*q = old[:len(old)-1]

	return last
}
