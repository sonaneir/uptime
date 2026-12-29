package monitor

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestDurationText(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0:                               "0 s",
		59900 * time.Millisecond:        "59 s",
		59*time.Minute + 59*time.Second: "59 min",
		2*time.Hour + 5*time.Minute:     "2 h 5 min",
		24 * time.Hour:                  "1 d 0 h",
		75*time.Hour + 20*time.Minute:   "3 d 3 h",
	} {
		assert.Equal(t, want, DurationText(d))
	}
}
