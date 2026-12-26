//go:build integration

package teams_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/teams/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/teams/app"
	"github.com/Olmedo1996/omni/internal/modules/teams/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// These tests run the team use cases over the real repository and PostgreSQL as the
// application user, so row level security and the constraints decide (spec 0019 §6).
// Authorization, users and roles are stand-ins: the isolation suite covers them through
// the real HTTP.

type authStub struct{ actor app.Actor }

func (a authStub) Authorize(context.Context, app.Perm) (app.Actor, error) { return a.actor, nil }

type usersStub struct{}

func (usersStub) UsersByIDsTx(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]app.User, error) {
	out := map[uuid.UUID]app.User{}
	for _, i := range ids {
		out[i] = app.User{DisplayName: "U", Email: i.String() + "@example.com"}
	}
	return out, nil
}

type tenantsStub struct{}

// LockTenantTx does what the tenancy module does: lock the company row until the
// transaction ends. The limit of teams relies on it.
func (tenantsStub) LockTenantTx(ctx context.Context) error {
	t, err := tx.From(ctx)
	if err != nil {
		return err
	}
	company, _ := tenancy.TenantID(ctx)
	_, err = t.Exec(ctx, `SELECT id FROM tenants WHERE id = $1 FOR NO KEY UPDATE`, company)
	return err
}

func (tenantsStub) RolesByUsersTx(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	for _, i := range ids {
		out[i] = "agent"
	}
	return out, nil
}

type env struct {
	d      *testdb.DB
	r      *tx.Runner
	svc    *app.Service
	tenant uuid.UUID
	admin  uuid.UUID
}

func newEnv(t *testing.T) env {
	t.Helper()
	return newEnvOn(t, testdb.NewMigrated(t))
}

// newEnvOn adds another company to the same database.
func newEnvOn(t *testing.T, d *testdb.DB) env {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	e := env{d: d, r: tx.NewRunner(d.AppPool, logger), tenant: id.New(), admin: id.New()}
	_, err := d.Pool.Exec(context.Background(), `INSERT INTO tenants (id, name) VALUES ($1, 'C')`, e.tenant)
	require.NoError(t, err)
	e.user(t, e.admin)
	e.svc = app.NewService(app.Deps{
		Auth: authStub{app.Actor{TenantID: e.tenant, UserID: e.admin}}, Tx: e.r,
		Repo: postgres.Repo{}, Tenants: tenantsStub{}, Users: usersStub{}, Clock: clock.System{}, IDs: id.Random{}, Logger: logger,
	})
	return e
}

// user adds a person to the company.
func (e env) user(t *testing.T, u uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	_, err := e.d.Pool.Exec(ctx, `INSERT INTO users (id, email, display_name) VALUES ($1, $2, 'U') ON CONFLICT DO NOTHING`, u, u.String()+"@example.com")
	require.NoError(t, err)
	_, err = e.d.Pool.Exec(ctx, `INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, 'agent')`, e.tenant, u)
	require.NoError(t, err)
}

func (e env) ctx() context.Context { return tenancy.WithTenantID(context.Background(), e.tenant) }

func (e env) scalar(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, e.d.Pool.QueryRow(context.Background(), sql, args...).Scan(&n))
	return n
}

// inTx runs fn in a transaction of the company, as other modules call the public methods.
func inTx[T any](t *testing.T, e env, fn func(ctx context.Context) (T, error)) T {
	t.Helper()
	var v T
	require.NoError(t, e.r.WithTenant(e.ctx(), func(ctx context.Context) error {
		var err error
		v, err = fn(ctx)
		return err
	}))
	return v
}

func ptr(s string) *string { return &s }

func TestTeams_CreateUpdateDelete(t *testing.T) {
	e := newEnv(t)
	tm, err := e.svc.Create(e.ctx(), "  Billing ", ptr("Invoices"))
	require.NoError(t, err)
	require.Equal(t, "Billing", tm.Name)
	require.Equal(t, "Invoices", tm.Description)
	require.Zero(t, tm.MemberCount)
	require.False(t, tm.IsMember)

	_, err = e.svc.Create(e.ctx(), "BILLING", nil)
	require.ErrorIs(t, err, domain.ErrNameTaken, "the name is unique whatever the case")

	other, err := e.svc.Create(e.ctx(), "Support", nil)
	require.NoError(t, err)
	_, err = e.svc.Update(e.ctx(), other.ID, ptr("billing"), nil, nil)
	require.ErrorIs(t, err, domain.ErrNameTaken)

	got, err := e.svc.Update(e.ctx(), tm.ID, nil, ptr(""), nil)
	require.NoError(t, err)
	require.Equal(t, "Billing", got.Name, "a field left out keeps its value")
	require.Empty(t, got.Description)

	list, err := e.svc.List(e.ctx())
	require.NoError(t, err)
	require.Len(t, list, 2)
	require.Equal(t, "Billing", list[0].Name, "by name")

	require.NoError(t, e.svc.Delete(e.ctx(), tm.ID))
	require.ErrorIs(t, e.svc.Delete(e.ctx(), tm.ID), domain.ErrNotFound)
	_, err = e.svc.Get(e.ctx(), tm.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = e.svc.Update(e.ctx(), tm.ID, ptr("X"), nil, nil)
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestTeams_Members(t *testing.T) {
	e := newEnv(t)
	tm, err := e.svc.Create(e.ctx(), "Billing", nil)
	require.NoError(t, err)
	agent := id.New()
	e.user(t, agent)

	ms, err := e.svc.AddMembers(e.ctx(), tm.ID, []uuid.UUID{agent, agent, e.admin})
	require.NoError(t, err)
	require.Len(t, ms, 2)
	_, err = e.svc.AddMembers(e.ctx(), tm.ID, []uuid.UUID{agent})
	require.NoError(t, err, "adding again is idempotent")

	stranger := id.New()
	_, err = e.svc.AddMembers(e.ctx(), tm.ID, []uuid.UUID{id.New(), stranger})
	require.ErrorIs(t, err, domain.ErrInvalidMember)
	require.Equal(t, 2, e.scalar(t, `SELECT count(*) FROM team_members WHERE team_id = $1`, tm.ID), "all or nothing")

	got, err := e.svc.Get(e.ctx(), tm.ID)
	require.NoError(t, err)
	require.Equal(t, 2, got.MemberCount)
	require.True(t, got.IsMember)

	ids := inTx(t, e, func(ctx context.Context) ([]uuid.UUID, error) { return e.svc.IDsOf(ctx, agent) })
	require.Equal(t, []uuid.UUID{tm.ID}, ids)

	require.NoError(t, e.svc.RemoveMember(e.ctx(), tm.ID, agent))
	require.NoError(t, e.svc.RemoveMember(e.ctx(), tm.ID, agent), "removing again is not an error")
	require.False(t, inTx(t, e, func(ctx context.Context) (bool, error) { return e.svc.IsMember(ctx, tm.ID, agent) }))

	// Leaving the company takes the person out of its teams.
	_, err = e.d.Pool.Exec(context.Background(), `DELETE FROM memberships WHERE tenant_id = $1 AND user_id = $2`, e.tenant, e.admin)
	require.NoError(t, err)
	require.Zero(t, e.scalar(t, `SELECT count(*) FROM team_members WHERE team_id = $1`, tm.ID))
}

func TestTeams_OtherCompanyIsInvisible(t *testing.T) {
	a := newEnv(t)
	b := newEnvOn(t, a.d)
	tm, err := b.svc.Create(b.ctx(), "Billing", nil)
	require.NoError(t, err)

	_, err = a.svc.Create(a.ctx(), "Billing", nil)
	require.NoError(t, err, "names are unique per company only")
	_, err = a.svc.Get(a.ctx(), tm.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
	require.False(t, inTx(t, a, func(ctx context.Context) (bool, error) { return a.svc.Exists(ctx, tm.ID) }))
	_, err = a.svc.AddMembers(a.ctx(), tm.ID, []uuid.UUID{a.admin})
	require.ErrorIs(t, err, domain.ErrNotFound)
	// A person of B is not a member of A.
	mine, err := a.svc.Create(a.ctx(), "Support", nil)
	require.NoError(t, err)
	_, err = a.svc.AddMembers(a.ctx(), mine.ID, []uuid.UUID{b.admin})
	require.ErrorIs(t, err, domain.ErrInvalidMember)
}

// race runs fn n times at once and returns the n errors.
func race(n int, fn func(i int) error) []error {
	start := make(chan struct{})
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = fn(i)
		}()
	}
	close(start)
	wg.Wait()
	return errs
}

func count(t *testing.T, errs []error, want error) (ok, matched int) {
	t.Helper()
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, want):
			matched++
		default:
			require.NoError(t, err, "an error that is not one of the expected outcomes")
		}
	}
	return ok, matched
}

func TestConcurrent_SameNameMakesOneTeam(t *testing.T) {
	e := newEnv(t)
	errs := race(10, func(i int) error {
		name := "Billing"
		if i%2 == 1 {
			name = strings.ToUpper(name)
		}
		_, err := e.svc.Create(e.ctx(), name, nil)
		return err
	})
	ok, taken := count(t, errs, domain.ErrNameTaken)
	require.Equal(t, 1, ok)
	require.Equal(t, 9, taken)
	require.Equal(t, 1, e.scalar(t, `SELECT count(*) FROM teams WHERE tenant_id = $1`, e.tenant))
}

func TestConcurrent_TheTeamLimitHolds(t *testing.T) {
	e := newEnv(t)
	for i := range domain.MaxTeamsPerTenant - 1 {
		_, err := e.svc.Create(e.ctx(), fmt.Sprintf("Team %d", i), nil)
		require.NoError(t, err)
	}
	errs := race(5, func(i int) error {
		_, err := e.svc.Create(e.ctx(), fmt.Sprintf("Late %d", i), nil)
		return err
	})
	ok, limited := count(t, errs, domain.ErrLimitReached)
	require.Equal(t, 1, ok)
	require.Equal(t, 4, limited)
	require.Equal(t, domain.MaxTeamsPerTenant, e.scalar(t, `SELECT count(*) FROM teams WHERE tenant_id = $1`, e.tenant))
}

func TestConcurrent_AddMembersAndDeleteLeaveNoOrphans(t *testing.T) {
	e := newEnv(t)
	tm, err := e.svc.Create(e.ctx(), "Billing", nil)
	require.NoError(t, err)
	errs := race(20, func(i int) error {
		if i == 10 {
			return e.svc.Delete(e.ctx(), tm.ID)
		}
		_, err := e.svc.AddMembers(e.ctx(), tm.ID, []uuid.UUID{e.admin})
		return err
	})
	_, _ = count(t, errs, domain.ErrNotFound)
	require.Zero(t, e.scalar(t, `SELECT count(*) FROM team_members WHERE team_id = $1`, tm.ID))
}
