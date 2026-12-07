// Package tx opens database transactions scoped to a tenant (tx.WithTenant) or explicitly
// global (tx.WithoutTenant), and carries the open transaction in the context so
// repositories take it with tx.From.
//
// Inside WithTenant the transaction runs `set_config('app.tenant_id', <id>, true)`: the
// row level security policies of tenant tables filter by that setting, which lives only
// until the transaction ends, so a pooled connection never keeps another tenant's id.
//
// ForUser opens a global transaction that also sets app.user_id to the authenticated user
// of the request (ADR-0037): the read-only per-user policies (memberships) let it list
// that user's rows of every tenant, and nothing else.
package tx

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"

	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Errors of the transaction helpers.
var (
	// ErrNoTx means the context carries no transaction: repositories of tenant tables
	// cannot query outside tx.WithTenant.
	ErrNoTx = errors.New("tx: no transaction in context")
	// ErrTenantMismatch means a nested WithTenant asked for another tenant.
	ErrTenantMismatch = errors.New("tx: nested transaction for another tenant")
	// ErrScopeMismatch means WithTenant and WithoutTenant were nested inside each other.
	ErrScopeMismatch = errors.New("tx: tenant and global transactions cannot be nested")
	// ErrNoPrincipal means ForUser found no authenticated user in the context.
	ErrNoPrincipal = errors.New("tx: no authenticated user in context")
)

// rollbackTimeout bounds the rollback, which runs even when the caller's context is
// cancelled so the connection does not go back to the pool mid-transaction.
const rollbackTimeout = 2 * time.Second

// Beginner starts transactions. *pgxpool.Pool implements it.
type Beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Runner opens transactions over a pool of the application user.
type Runner struct {
	db     Beginner
	logger *slog.Logger
}

// NewRunner returns a Runner over db (normally the application *pgxpool.Pool).
func NewRunner(db Beginner, logger *slog.Logger) *Runner {
	return &Runner{db: db, logger: logger}
}

type state struct {
	tx     pgx.Tx
	tenant uuid.UUID
	global bool
	// user is set in a global transaction opened by ForUser (app.user_id).
	user uuid.UUID
}

type stateKey struct{}

func current(ctx context.Context) (state, bool) {
	s, ok := ctx.Value(stateKey{}).(state)
	return s, ok
}

// From returns the transaction of ctx, or ErrNoTx.
func From(ctx context.Context) (pgx.Tx, error) {
	s, ok := current(ctx)
	if !ok {
		return nil, ErrNoTx
	}
	return s.tx, nil
}

// Scope reports the scope of the transaction in ctx: its tenant (uuid.Nil if global),
// whether there is a transaction at all, and whether it is global. jobs.InsertTx uses it
// so a job enqueued inside WithoutTenant carries no tenant even if ctx has one.
func Scope(ctx context.Context) (tenantID uuid.UUID, inTx, global bool) {
	s, ok := current(ctx)
	if !ok {
		return uuid.Nil, false, false
	}
	return s.tenant, true, s.global
}

// WithTenant runs fn in a transaction of the tenant in ctx. Without a tenant it returns
// tenancy.ErrNoTenant before touching the database. Nested inside a transaction of the
// same tenant it reuses it; another tenant returns ErrTenantMismatch and a global one
// ErrScopeMismatch. fn returning an error, or panicking, rolls back.
func (r *Runner) WithTenant(ctx context.Context, fn func(ctx context.Context) error) error {
	tenant, ok := tenancy.TenantID(ctx)
	if !ok {
		return tenancy.ErrNoTenant
	}
	if s, ok := current(ctx); ok {
		switch {
		case s.global:
			return ErrScopeMismatch
		case s.tenant != tenant:
			return ErrTenantMismatch
		}
		return fn(ctx)
	}
	return r.run(ctx, state{tenant: tenant}, func(ctx context.Context, t pgx.Tx) error {
		if _, err := t.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenant.String()); err != nil {
			return fmt.Errorf("tx: set tenant: %w", err)
		}
		return fn(ctx)
	})
}

// WithoutTenant runs fn in a global transaction, for global tables (users) and system
// tasks. reason is a fixed text from the code ("identity.ensure_dev_user"), logged at
// debug level and set as the omni.tx.reason span attribute. With row level security
// such a transaction sees no row of tenant tables. Nested inside another global
// transaction it reuses it; inside WithTenant it returns ErrScopeMismatch.
func (r *Runner) WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error {
	if reason == "" {
		return errors.New("tx: WithoutTenant needs a reason")
	}
	if s, ok := current(ctx); ok {
		if !s.global || s.user != uuid.Nil {
			return ErrScopeMismatch
		}
		return fn(ctx)
	}
	ctx, span := otel.Tracer("github.com/Olmedo1996/omni/internal/platform/tx").Start(ctx, "tx.without_tenant")
	defer span.End()
	span.SetAttributes(attribute.String("omni.tx.reason", reason))
	r.logger.DebugContext(ctx, "global transaction", slog.String("reason", reason))

	return r.run(ctx, state{global: true}, func(ctx context.Context, _ pgx.Tx) error { return fn(ctx) })
}

// ForUser runs fn in a global transaction with app.user_id set to the user of the
// authenticated principal of ctx (ADR-0037), for the per-user read-only policies ("my
// companies" without an active company). The user always comes from auth.PrincipalFrom,
// never from a parameter. Without a principal it returns ErrNoPrincipal before touching
// the database. reason is logged like in WithoutTenant. Nested inside a ForUser of the
// same user it reuses it; inside any other transaction, or with another user, it returns
// ErrScopeMismatch, and so do WithTenant and WithoutTenant inside it.
func (r *Runner) ForUser(ctx context.Context, reason string, fn func(ctx context.Context) error) error {
	if reason == "" {
		return errors.New("tx: ForUser needs a reason")
	}
	p, ok := auth.PrincipalFrom(ctx)
	if !ok || p.UserID == uuid.Nil {
		return ErrNoPrincipal
	}
	if s, ok := current(ctx); ok {
		if !s.global || s.user != p.UserID {
			return ErrScopeMismatch
		}
		return fn(ctx)
	}
	ctx, span := otel.Tracer("github.com/Olmedo1996/omni/internal/platform/tx").Start(ctx, "tx.for_user")
	defer span.End()
	span.SetAttributes(attribute.String("omni.tx.reason", reason))
	r.logger.DebugContext(ctx, "per-user transaction", slog.String("reason", reason))

	return r.run(ctx, state{global: true, user: p.UserID}, func(ctx context.Context, t pgx.Tx) error {
		if _, err := t.Exec(ctx, "SELECT set_config('app.user_id', $1, true)", p.UserID.String()); err != nil {
			return fmt.Errorf("tx: set user: %w", err)
		}
		return fn(ctx)
	})
}

func (r *Runner) run(ctx context.Context, s state, fn func(ctx context.Context, t pgx.Tx) error) error {
	t, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("tx: begin: %w", err)
	}
	s.tx = t
	committed := false
	// Rolls back on error, on panic (then re-panics) and on runtime.Goexit (t.FailNow in
	// a test), so a transaction never stays open holding its connection and locks.
	defer func() {
		if committed {
			return
		}
		p := recover()
		r.rollback(ctx, t)
		if p != nil {
			panic(p)
		}
	}()
	if err := fn(context.WithValue(ctx, stateKey{}, s), t); err != nil {
		return err
	}
	if err := t.Commit(ctx); err != nil {
		return fmt.Errorf("tx: commit: %w", err)
	}
	committed = true
	return nil
}

func (r *Runner) rollback(ctx context.Context, t pgx.Tx) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
	defer cancel()
	if err := t.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		r.logger.WarnContext(ctx, "rollback failed", slog.String("err", err.Error()))
	}
}
