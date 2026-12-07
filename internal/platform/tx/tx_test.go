package tx_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"runtime"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

var (
	tenantA = uuid.MustParse("0190c8a2-0000-7000-8000-00000000000a")
	tenantB = uuid.MustParse("0190c8a2-0000-7000-8000-00000000000b")
	discard = slog.New(slog.NewTextHandler(io.Discard, nil))
)

// fakeDB records what the runner does without a database.
type fakeDB struct {
	begins int
	last   *fakeTx
}

func (f *fakeDB) Begin(context.Context) (pgx.Tx, error) {
	f.begins++
	f.last = &fakeTx{}
	return f.last, nil
}

type fakeTx struct {
	pgx.Tx            // nil: calling anything not overridden panics
	execs             []string
	committed, rolled bool
	rollbackCtxErr    error
}

func (t *fakeTx) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	t.execs = append(t.execs, sql)
	return pgconn.CommandTag{}, nil
}

func (t *fakeTx) Commit(context.Context) error { t.committed = true; return nil }

func (t *fakeTx) Rollback(ctx context.Context) error {
	t.rolled = true
	t.rollbackCtxErr = ctx.Err()
	return nil
}

func noop(context.Context) error { return nil }

func TestWithTenant_WithoutTenantInContextNeverTouchesTheDatabase(t *testing.T) {
	db := &fakeDB{}
	r := tx.NewRunner(db, discard)

	called := false
	err := r.WithTenant(context.Background(), func(context.Context) error { called = true; return nil })
	require.ErrorIs(t, err, tenancy.ErrNoTenant)
	require.False(t, called)
	require.Zero(t, db.begins)

	err = r.WithTenant(tenancy.WithTenantID(context.Background(), uuid.Nil), noop)
	require.ErrorIs(t, err, tenancy.ErrNoTenant)
	require.Zero(t, db.begins)
}

func TestWithTenant_SetsTenantAndCommits(t *testing.T) {
	db := &fakeDB{}
	r := tx.NewRunner(db, discard)
	ctx := tenancy.WithTenantID(context.Background(), tenantA)

	err := r.WithTenant(ctx, func(ctx context.Context) error {
		got, err := tx.From(ctx)
		require.NoError(t, err)
		require.Same(t, db.last, got)
		id, inTx, global := tx.Scope(ctx)
		require.Equal(t, tenantA, id)
		require.True(t, inTx)
		require.False(t, global)
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, 1, db.begins)
	require.Equal(t, []string{"SELECT set_config('app.tenant_id', $1, true)"}, db.last.execs)
	require.True(t, db.last.committed)
	require.False(t, db.last.rolled)
}

func TestWithTenant_ErrorRollsBack(t *testing.T) {
	db := &fakeDB{}
	r := tx.NewRunner(db, discard)
	boom := errors.New("boom")
	err := r.WithTenant(tenancy.WithTenantID(context.Background(), tenantA), func(context.Context) error { return boom })
	require.ErrorIs(t, err, boom)
	require.True(t, db.last.rolled)
	require.False(t, db.last.committed)
}

func TestWithTenant_PanicRollsBackAndRepanics(t *testing.T) {
	db := &fakeDB{}
	r := tx.NewRunner(db, discard)
	require.PanicsWithValue(t, "boom", func() {
		_ = r.WithTenant(tenancy.WithTenantID(context.Background(), tenantA), func(context.Context) error { panic("boom") })
	})
	require.True(t, db.last.rolled)
	require.False(t, db.last.committed)
}

func TestWithTenant_GoexitRollsBack(t *testing.T) {
	db := &fakeDB{}
	r := tx.NewRunner(db, discard)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = r.WithTenant(tenancy.WithTenantID(context.Background(), tenantA), func(context.Context) error {
			runtime.Goexit() // what t.FailNow does
			return nil
		})
	}()
	<-done
	require.True(t, db.last.rolled)
	require.False(t, db.last.committed)
}

func TestWithTenant_RollbackIgnoresCancelledContext(t *testing.T) {
	db := &fakeDB{}
	r := tx.NewRunner(db, discard)
	ctx, cancel := context.WithCancel(tenancy.WithTenantID(context.Background(), tenantA))
	err := r.WithTenant(ctx, func(context.Context) error { cancel(); return context.Canceled })
	require.ErrorIs(t, err, context.Canceled)
	require.True(t, db.last.rolled)
	require.NoError(t, db.last.rollbackCtxErr, "rollback runs with a live context")
}

func TestWithTenant_Nested(t *testing.T) {
	db := &fakeDB{}
	r := tx.NewRunner(db, discard)
	ctx := tenancy.WithTenantID(context.Background(), tenantA)

	err := r.WithTenant(ctx, func(ctx context.Context) error {
		outer, _ := tx.From(ctx)
		// Same tenant: reuses the outer transaction.
		require.NoError(t, r.WithTenant(ctx, func(ctx context.Context) error {
			inner, _ := tx.From(ctx)
			require.Same(t, outer, inner)
			return nil
		}))
		// Another tenant: refused.
		err := r.WithTenant(tenancy.WithTenantID(ctx, tenantB), noop)
		require.ErrorIs(t, err, tx.ErrTenantMismatch)
		// Global inside tenant: refused.
		err = r.WithoutTenant(ctx, "test.mix", noop)
		require.ErrorIs(t, err, tx.ErrScopeMismatch)
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, 1, db.begins)
}

func TestWithoutTenant(t *testing.T) {
	db := &fakeDB{}
	r := tx.NewRunner(db, discard)
	// Even with a tenant in the context, the transaction is global.
	ctx := tenancy.WithTenantID(context.Background(), tenantA)

	err := r.WithoutTenant(ctx, "test.global", func(ctx context.Context) error {
		id, inTx, global := tx.Scope(ctx)
		require.Equal(t, uuid.Nil, id)
		require.True(t, inTx)
		require.True(t, global)
		// Tenant inside global: refused.
		require.ErrorIs(t, r.WithTenant(ctx, noop), tx.ErrScopeMismatch)
		// Global inside global: reused.
		require.NoError(t, r.WithoutTenant(ctx, "test.nested", noop))
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, 1, db.begins)
	require.Empty(t, db.last.execs, "no set_config")
	require.True(t, db.last.committed)
}

func TestWithoutTenant_RequiresReason(t *testing.T) {
	r := tx.NewRunner(&fakeDB{}, discard)
	require.Error(t, r.WithoutTenant(context.Background(), "", noop))
}

func TestFrom_WithoutTransaction(t *testing.T) {
	_, err := tx.From(context.Background())
	require.ErrorIs(t, err, tx.ErrNoTx)
	_, inTx, _ := tx.Scope(context.Background())
	require.False(t, inTx)
}

var (
	userA = uuid.MustParse("0190c8a2-0000-7000-8000-0000000000a1")
	userB = uuid.MustParse("0190c8a2-0000-7000-8000-0000000000b1")
)

func TestForUser_WithoutPrincipalNeverTouchesTheDatabase(t *testing.T) {
	db := &fakeDB{}
	r := tx.NewRunner(db, discard)
	called := false
	err := r.ForUser(context.Background(), "test.mine", func(context.Context) error { called = true; return nil })
	require.ErrorIs(t, err, tx.ErrNoPrincipal)
	require.False(t, called)
	err = r.ForUser(auth.WithPrincipal(context.Background(), auth.Principal{}), "test.mine", noop)
	require.ErrorIs(t, err, tx.ErrNoPrincipal, "a principal without user is no principal")
	require.Zero(t, db.begins)
}

func TestForUser_SetsTheUserOfThePrincipal(t *testing.T) {
	db := &fakeDB{}
	r := tx.NewRunner(db, discard)
	// A tenant in the context does not matter: the transaction is global plus the user.
	ctx := tenancy.WithTenantID(auth.WithPrincipal(context.Background(), auth.Principal{UserID: userA}), tenantA)

	err := r.ForUser(ctx, "test.mine", func(ctx context.Context) error {
		id, inTx, global := tx.Scope(ctx)
		require.Equal(t, uuid.Nil, id)
		require.True(t, inTx)
		require.True(t, global)
		// Same user: reused.
		require.NoError(t, r.ForUser(ctx, "test.nested", noop))
		// Another user, a plain global or a tenant transaction inside: refused.
		other := auth.WithPrincipal(ctx, auth.Principal{UserID: userB})
		require.ErrorIs(t, r.ForUser(other, "test.other", noop), tx.ErrScopeMismatch)
		require.ErrorIs(t, r.WithoutTenant(ctx, "test.global", noop), tx.ErrScopeMismatch)
		require.ErrorIs(t, r.WithTenant(ctx, noop), tx.ErrScopeMismatch)
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, 1, db.begins)
	require.Equal(t, []string{"SELECT set_config('app.user_id', $1, true)"}, db.last.execs)
	require.True(t, db.last.committed)
}

func TestForUser_RefusedInsideOtherScopes(t *testing.T) {
	db := &fakeDB{}
	r := tx.NewRunner(db, discard)
	ctx := tenancy.WithTenantID(auth.WithPrincipal(context.Background(), auth.Principal{UserID: userA}), tenantA)
	require.NoError(t, r.WithTenant(ctx, func(ctx context.Context) error {
		require.ErrorIs(t, r.ForUser(ctx, "test.mine", noop), tx.ErrScopeMismatch)
		return nil
	}))
	require.NoError(t, r.WithoutTenant(ctx, "test.global", func(ctx context.Context) error {
		require.ErrorIs(t, r.ForUser(ctx, "test.mine", noop), tx.ErrScopeMismatch)
		return nil
	}))
}

func TestForUser_RequiresReason(t *testing.T) {
	r := tx.NewRunner(&fakeDB{}, discard)
	ctx := auth.WithPrincipal(context.Background(), auth.Principal{UserID: userA})
	require.Error(t, r.ForUser(ctx, "", noop))
}
