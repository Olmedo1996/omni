//go:build integration

package integrations_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/integrations/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/integrations/app"
	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
)

// A check asked while another ran used to be lost: the running job took the new job's
// place (unique while running) and its save wrote back the next check it had read.
func TestHealthRepo_CheckAskedDuringACheckIsKept(t *testing.T) {
	e := newEnv(t)
	c := e.company(t)
	conn, err := e.connect(t, c, "acct-health", "tok")
	require.NoError(t, err)
	repo := postgres.HealthRepo{}
	now := time.Now().UTC().Truncate(time.Microsecond)

	claim := func(at time.Time) app.HealthRow {
		var row app.HealthRow
		require.NoError(t, e.in(t, c, func(ctx context.Context) error {
			var ok bool
			row, ok, err = repo.ClaimCheck(ctx, c.id, conn.ID, at, at.Add(-domain.CheckClaimTTL))
			require.True(t, ok)
			return err
		}))
		return row
	}
	save := func(row app.HealthRow, at time.Time) (bool, bool) {
		var saved, again bool
		require.NoError(t, e.in(t, c, func(ctx context.Context) error {
			saved, again, err = repo.SaveHealth(ctx, app.HealthSave{
				TenantID: c.id, ConnectionID: conn.ID, Claimed: row.Claimed, State: domain.HealthOK,
				CheckedAt: &at, NextCheckAt: at.Add(domain.CheckEvery), ReadNextCheckAt: row.NextCheckAt, Now: at,
			})
			return err
		}))
		return saved, again
	}

	// The first claim makes the row due at the job's time, not at the later now() of the
	// database, so the first check asks the provider.
	_, _ = e.d.Pool.Exec(context.Background(), `DELETE FROM connection_health WHERE connection_id = $1`, conn.ID)
	row := claim(now)
	require.False(t, row.NextCheckAt.After(now), "a first check is due")

	saved, again := save(row, now)
	require.True(t, saved)
	require.False(t, again, "nothing was asked meanwhile")

	// "Check now" while the next check runs: the save keeps it and says to check again.
	later := now.Add(time.Minute)
	row = claim(later)
	require.NoError(t, e.in(t, c, func(ctx context.Context) error {
		ok, err := repo.RequestCheck(ctx, c.id, conn.ID, later.Add(time.Second), later.Add(-domain.CheckNowEvery))
		require.True(t, ok)
		return err
	}))
	saved, again = save(row, later.Add(2*time.Second))
	require.True(t, saved)
	require.True(t, again)
	var next time.Time
	require.NoError(t, e.d.Pool.QueryRow(context.Background(),
		`SELECT next_check_at FROM connection_health WHERE connection_id = $1`, conn.ID).Scan(&next))
	require.True(t, next.Equal(later.Add(time.Second)), "the asked check stays due: %s", next)

	// The second run saves normally.
	row = claim(later.Add(3 * time.Second))
	saved, again = save(row, later.Add(4*time.Second))
	require.True(t, saved)
	require.False(t, again)
}
