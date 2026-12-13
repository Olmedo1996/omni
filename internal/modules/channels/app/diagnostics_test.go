package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/app"
	"github.com/Olmedo1996/omni/internal/modules/channels/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

type diagAuth struct{ err error }

func (a diagAuth) Manage(context.Context) error { return a.err }

type diagInboxes struct{ err error }

func (d diagInboxes) ConnectionOf(context.Context, uuid.UUID) (uuid.UUID, error) {
	return connID, d.err
}

type diagRepo struct {
	sum  app.Summary
	rows []app.ReceiptRow
	last app.ListQuery
	err  error
}

func (d *diagRepo) Summary(context.Context, uuid.UUID, time.Time, time.Time) (app.Summary, error) {
	return d.sum, nil
}

func (d *diagRepo) List(_ context.Context, _ uuid.UUID, q app.ListQuery) ([]app.ReceiptRow, error) {
	d.last = q
	return d.rows, nil
}

func (d *diagRepo) Replay(context.Context, uuid.UUID, uuid.UUID) (int32, error) { return 1, d.err }

type replays struct{ n int }

func (r *replays) EnqueueReplay(context.Context, uuid.UUID, uuid.UUID, int32) error {
	r.n++
	return nil
}

func diagService(auth diagAuth, in diagInboxes, repo *diagRepo, rp *replays) *app.Service {
	return app.NewService(app.Deps{Tx: &fakeTx{}, Auth: auth, Inboxes: in, Diag: repo, Replays: rp, Clock: fixedClock{}})
}

func tctx() context.Context { return ptenancy.WithTenantID(context.Background(), tenant) }

func TestDiagnostics_Health(t *testing.T) {
	seen := t0
	for name, c := range map[string]struct {
		sum  app.Summary
		want string
	}{
		"never received": {app.Summary{}, domain.HealthWaiting},
		"healthy":        {app.Summary{Processed: 3, LastReceivedAt: &seen}, domain.HealthHealthy},
		"failed wins":    {app.Summary{Failed: 1, StalePending: 1, LastReceivedAt: &seen}, domain.HealthFailing},
		"stale backlog":  {app.Summary{Pending: 2, StalePending: 1, LastReceivedAt: &seen}, domain.HealthBacklog},
		"fresh pending":  {app.Summary{Pending: 2, LastReceivedAt: &seen}, domain.HealthHealthy},
	} {
		t.Run(name, func(t *testing.T) {
			d, err := diagService(diagAuth{}, diagInboxes{}, &diagRepo{sum: c.sum}, &replays{}).Diagnostics(tctx(), uuid.New(), "", "", 0)
			require.NoError(t, err)
			require.Equal(t, c.want, d.Health)
		})
	}
}

func TestDiagnostics_PagingAndFilters(t *testing.T) {
	rows := make([]app.ReceiptRow, 3)
	for i := range rows {
		rows[i] = app.ReceiptRow{ID: uuid.New(), ReceivedAt: t0.Add(-time.Duration(i) * time.Minute)}
	}
	repo := &diagRepo{rows: rows}
	s := diagService(diagAuth{}, diagInboxes{}, repo, &replays{})

	d, err := s.Diagnostics(tctx(), uuid.New(), "failed", "", 2)
	require.NoError(t, err)
	require.Len(t, d.Items, 2, "the extra row only says there is a next page")
	require.NotEmpty(t, d.Next)
	require.Equal(t, 3, repo.last.Limit)
	require.Equal(t, "failed", repo.last.Status)

	_, err = s.Diagnostics(tctx(), uuid.New(), "", d.Next, 2)
	require.NoError(t, err)
	require.Equal(t, rows[1].ID, repo.last.After.ID)
	require.True(t, rows[1].ReceivedAt.Equal(repo.last.After.ReceivedAt))

	_, err = s.Diagnostics(tctx(), uuid.New(), "", "garbage", 2)
	require.ErrorIs(t, err, domain.ErrInvalidCursor)
	_, err = s.Diagnostics(tctx(), uuid.New(), "bogus", "", 2)
	require.ErrorIs(t, err, domain.ErrInvalidFilter)

	_, err = s.Diagnostics(tctx(), uuid.New(), "", "", 10_000)
	require.NoError(t, err)
	require.Equal(t, app.MaxLimit+1, repo.last.Limit, "the page size is capped")
}

func TestReplay_RequiresPermissionAndEnqueuesOnce(t *testing.T) {
	denied := errors.New("forbidden")
	rp := &replays{}
	require.ErrorIs(t, diagService(diagAuth{err: denied}, diagInboxes{}, &diagRepo{}, rp).Replay(tctx(), uuid.New(), uuid.New()), denied)
	require.Zero(t, rp.n, "no permission, no job")

	require.ErrorIs(t, diagService(diagAuth{}, diagInboxes{err: domain.ErrInboxNotFound}, &diagRepo{}, rp).Replay(tctx(), uuid.New(), uuid.New()), domain.ErrInboxNotFound)
	require.ErrorIs(t, diagService(diagAuth{}, diagInboxes{}, &diagRepo{err: domain.ErrReceiptNotReplayable}, rp).Replay(tctx(), uuid.New(), uuid.New()), domain.ErrReceiptNotReplayable)
	require.Zero(t, rp.n, "a receipt that is not failed queues nothing")

	require.NoError(t, diagService(diagAuth{}, diagInboxes{}, &diagRepo{}, rp).Replay(tctx(), uuid.New(), uuid.New()))
	require.Equal(t, 1, rp.n)
}

func TestDiagnostics_UnavailableWithoutPorts(t *testing.T) {
	s := app.NewService(app.Deps{Tx: &fakeTx{}})
	_, err := s.Diagnostics(tctx(), uuid.New(), "", "", 0)
	require.ErrorIs(t, err, domain.ErrUnavailable)
}
