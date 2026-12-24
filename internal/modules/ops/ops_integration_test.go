//go:build integration

package ops_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/ops"
	ojobs "github.com/Olmedo1996/omni/internal/modules/ops/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
)

// recorder stands in for River: it keeps the alerts queued by committed transactions only
// in spirit (each call is counted), which is enough to see one email per change.
type recorder struct {
	mu     sync.Mutex
	alerts []ojobs.SendAlertArgs
}

func (r *recorder) InsertTx(_ context.Context, args river.JobArgs, _ *river.InsertOpts) (*rivertype.JobInsertResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if a, ok := args.(ojobs.SendAlertArgs); ok {
		r.alerts = append(r.alerts, a)
	}
	return &rivertype.JobInsertResult{}, nil
}

func (r *recorder) list() []ojobs.SendAlertArgs {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]ojobs.SendAlertArgs(nil), r.alerts...)
}

func states(rs []ops.Result) map[string]ops.Result {
	m := map[string]ops.Result{}
	for _, r := range rs {
		m[r.Name] = r
	}
	return m
}

func TestChecks_OneEmailPerChange(t *testing.T) {
	ctx := context.Background()
	db := testdb.NewMigrated(t)
	rec := &recorder{}
	now := time.Now().UTC()
	m := ops.New(ops.Deps{Pool: db.AppPool, Jobs: rec, AlertEmail: "ops@example.com", Clock: clock.Fixed(now)})

	// A clean installation: everything ok, nothing sent.
	rs, err := m.Check(ctx)
	require.NoError(t, err)
	for _, r := range rs {
		assert.Equal(t, ops.StateOK, r.State, r.Name+": "+r.Detail)
	}
	assert.Empty(t, rec.list())

	// A job gave up and another waits too long: two checks fail.
	_, err = db.Pool.Exec(ctx, `
INSERT INTO river_job (kind, args, queue, max_attempts, attempt, state, priority, finalized_at, attempted_at)
VALUES ('test.gave_up', '{}', 'default', 1, 1, 'discarded', 1, now(), now())`)
	require.NoError(t, err)
	_, err = db.Pool.Exec(ctx, `
INSERT INTO river_job (kind, args, queue, max_attempts, state, priority, scheduled_at)
VALUES ('test.waiting', '{}', 'nowhere', 1, 'available', 1, now() - interval '1 hour')`)
	require.NoError(t, err)

	// Two runs at once: each change is told once.
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := m.Check(ctx)
			assert.NoError(t, err)
		}()
	}
	wg.Wait()
	alerts := rec.list()
	require.Len(t, alerts, 2, "%+v", alerts)
	got := map[string]ojobs.SendAlertArgs{}
	for _, a := range alerts {
		got[a.Check] = a
	}
	assert.Equal(t, "failing", string(got["jobs_discarded"].Alert))
	assert.Contains(t, got["jobs_discarded"].Detail, "test.gave_up: 1")
	assert.Equal(t, "failing", string(got["jobs_stuck"].Alert))

	// The waiting job goes: one "resolved".
	_, err = db.Pool.Exec(ctx, `DELETE FROM river_job WHERE kind = 'test.waiting'`)
	require.NoError(t, err)
	_, err = m.Check(ctx)
	require.NoError(t, err)
	alerts = rec.list()
	require.Len(t, alerts, 3)
	assert.Equal(t, "jobs_stuck", alerts[2].Check)
	assert.Equal(t, "resolved", string(alerts[2].Alert))
}

func TestBackupRecordAndStatus(t *testing.T) {
	ctx := context.Background()
	db := testdb.NewMigrated(t)
	now := time.Now().UTC()
	// Without OPS_ALERT_EMAIL nothing is queued, and the status still shows the checks.
	m := ops.New(ops.Deps{Pool: db.AppPool, Clock: clock.Fixed(now)})

	rs, err := m.Status(ctx)
	require.NoError(t, err)
	assert.Equal(t, ops.StateOK, states(rs)["backup_age"].State)

	require.NoError(t, m.RecordBackup(ctx, false, 0))
	rs, err = m.Status(ctx)
	require.NoError(t, err)
	assert.Equal(t, ops.StateFailing, states(rs)["backup_age"].State)

	require.NoError(t, m.RecordBackup(ctx, true, 1234))
	rs, err = m.Check(ctx)
	require.NoError(t, err)
	assert.Equal(t, ops.StateOK, states(rs)["backup_age"].State, states(rs)["backup_age"].Detail)

	// A day later without a new backup it fails.
	later := ops.New(ops.Deps{Pool: db.AppPool, Clock: clock.Fixed(now.Add(27 * time.Hour))})
	rs, err = later.Check(ctx)
	require.NoError(t, err)
	assert.Equal(t, ops.StateFailing, states(rs)["backup_age"].State)
}
