package task

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// The registered check timeout is twice the poll interval, floored at the minimum healthchecks.io accepts
func TestHealthcheckTimeout(t *testing.T) {
	cases := []struct {
		name         string
		pollDuration time.Duration
		want         time.Duration
	}{
		{"sub-second poll gets the floor", 500 * time.Millisecond, time.Minute},
		{"short poll gets the floor", 20 * time.Second, time.Minute},
		{"poll at half the floor gets exactly the floor", 30 * time.Second, time.Minute},
		{"longer poll is doubled", 45 * time.Second, 90 * time.Second},
		{"long poll is doubled", 5 * time.Minute, 10 * time.Minute},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, healthcheckTimeout(c.pollDuration))
		})
	}
}
