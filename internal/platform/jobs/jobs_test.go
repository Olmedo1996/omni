package jobs_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

func TestDefaultQueues(t *testing.T) {
	q := jobs.DefaultQueues()
	require.Equal(t, 10, q[river.QueueDefault].MaxWorkers)
	require.Equal(t, 5, q[jobs.QueueEmail].MaxWorkers, "spec 0003: email queue")
}

type plainArgs struct{}

func (plainArgs) Kind() string { return "test.plain" }

type companyArgs struct{ Tenant uuid.UUID }

func (companyArgs) Kind() string          { return "test.company" }
func (a companyArgs) TenantID() uuid.UUID { return a.Tenant }

func TestWorkers_Registered(t *testing.T) {
	ws := jobs.NewWorkers()
	require.Empty(t, ws.Registered())

	jobs.AddWorker(ws, river.WorkFunc(func(context.Context, *river.Job[plainArgs]) error { return nil }))
	jobs.AddWorker(ws, river.WorkFunc(func(context.Context, *river.Job[companyArgs]) error { return nil }))

	require.Equal(t, []jobs.KindInfo{
		{Kind: "test.plain", TenantScoped: false},
		{Kind: "test.company", TenantScoped: true},
	}, ws.Registered())
	require.Equal(t, 2, ws.Len())
}
