package jobs_test

import (
	"testing"

	"github.com/riverqueue/river"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

func TestDefaultQueues(t *testing.T) {
	q := jobs.DefaultQueues()
	require.Equal(t, 10, q[river.QueueDefault].MaxWorkers)
	require.Equal(t, 5, q[jobs.QueueEmail].MaxWorkers, "spec 0003: email queue")
}
