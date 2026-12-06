package clock_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/clock"
)

func TestSystem(t *testing.T) {
	var c clock.Clock = clock.System{}
	before := time.Now()
	now := c.Now()
	require.False(t, now.Before(before))
	require.Equal(t, time.UTC, now.Location())
}

func TestFixed(t *testing.T) {
	at := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	var c clock.Clock = clock.Fixed(at)
	require.Equal(t, at, c.Now())
	require.Equal(t, at, c.Now())
}
