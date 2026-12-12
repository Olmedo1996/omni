//go:build integration

package inboxes_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/inboxes/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/inboxes/app"
	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/modules/integrations/devprovider"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// These tests run the inbox use cases over the real repository, the real integrations
// module and PostgreSQL as the application user, so row level security and the
// constraints decide. Only authorization, users and company roles are stand-ins: those
// belong to other modules and are covered in the isolation suite through the real HTTP.

type authStub struct{ actor app.Actor }

func (a *authStub) Authorize(_ context.Context, p app.Perm) (app.Actor, error) {
	if p == app.PermManage && !a.actor.Admin {
		return app.Actor{}, io.ErrClosedPipe
	}
	return a.actor, nil
}

type usersStub struct{}

func (usersStub) UsersByIDsTx(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]app.User, error) {
	out := map[uuid.UUID]app.User{}
	for _, i := range ids {
		out[i] = app.User{DisplayName: "U", Email: i.String() + "@example.com"}
	}
	return out, nil
}

type tenantsStub struct{}

func (tenantsStub) LockTenantTx(context.Context) error { return nil }
func (tenantsStub) RolesByUsersTx(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	for _, i := range ids {
		out[i] = "agent"
	}
	return out, nil
}

type env struct {
	d      *testdb.DB
	svc    *app.Service
	auth   *authStub
	conns  *integrations.Module
	r      *tx.Runner
	tenant uuid.UUID
	admin  uuid.UUID
}

func newEnv(t *testing.T) env {
	t.Helper()
	d := testdb.NewMigrated(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	keys, err := credcrypt.NewKeyring("1:" + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{5}, 32)))
	require.NoError(t, err)
	conns := integrations.New(integrations.Deps{Pool: d.AppPool, Logger: logger, Keyring: keys, PublicURL: "https://app.example.com"})
	require.NoError(t, devprovider.Register(conns))
	conns.Freeze()

	e := env{d: d, conns: conns, r: tx.NewRunner(d.AppPool, logger), tenant: id.New(), admin: id.New()}
	ctx := context.Background()
	_, err = d.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'C')`, e.tenant)
	require.NoError(t, err)
	e.user(t, e.admin, "admin")
	e.auth = &authStub{actor: app.Actor{TenantID: e.tenant, UserID: e.admin, Admin: true}}
	e.svc = app.NewService(app.Deps{
		Auth: e.auth, Tx: e.r, Repo: postgres.Repo{}, Tenants: tenantsStub{}, Users: usersStub{}, Connections: conns,
		Clock: clock.System{}, IDs: id.Random{}, Logger: logger,
	})
	return e
}

// user adds a person to the company with a role.
func (e env) user(t *testing.T, u uuid.UUID, role string) {
	t.Helper()
	ctx := context.Background()
	_, err := e.d.Pool.Exec(ctx, `INSERT INTO users (id, email, display_name) VALUES ($1, $2, 'U')`, u, u.String()+"@example.com")
	require.NoError(t, err)
	_, err = e.d.Pool.Exec(ctx, `INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, $3)`, e.tenant, u, role)
	require.NoError(t, err)
}

func (e env) ctx() context.Context { return tenancy.WithTenantID(context.Background(), e.tenant) }

// inbox creates an inbox with its connection, as the create use case will, through the
// public pieces: prepare, verify, then one transaction for the connection and the inbox.
func (e env) inbox(t *testing.T, name string) domain.Inbox {
	t.Helper()
	p, err := e.conns.Prepare(e.ctx(), "dev_fake", map[string]string{"account": "acct-" + id.New().String()}, map[string]string{"token": "t"})
	require.NoError(t, err)
	var in domain.Inbox
	require.NoError(t, e.r.WithTenant(e.ctx(), func(ctx context.Context) error {
		c, err := e.conns.ConnectTx(ctx, p, e.admin)
		if err != nil {
			return err
		}
		st, err := domain.NewSettings(name, nil, nil, nil, nil)
		if err != nil {
			return err
		}
		in = domain.Inbox{ID: id.New(), ConnectionID: c.ID, Settings: st}
		return postgres.Repo{}.Insert(ctx, e.tenant, app.NewInbox{ID: in.ID, ConnectionID: c.ID, CreatedBy: e.admin, Settings: st, Now: clock.System{}.Now()})
	}))
	return in
}

func TestVisibilityByRole(t *testing.T) {
	e := newEnv(t)
	mine, theirs := e.inbox(t, "Mine"), e.inbox(t, "Theirs")
	agent := id.New()
	e.user(t, agent, "agent")
	_, err := e.svc.AddMembers(e.ctx(), mine.ID, []uuid.UUID{agent})
	require.NoError(t, err)

	all, err := e.svc.List(e.ctx(), false)
	require.NoError(t, err)
	require.Len(t, all, 2, "the admin sees every inbox")
	for _, v := range all {
		require.NotNil(t, v.Connection.Admin)
		require.Nil(t, v.Connection.Admin.WebhookURL)
	}

	e.auth.actor = app.Actor{TenantID: e.tenant, UserID: agent}
	own, err := e.svc.List(e.ctx(), true)
	require.NoError(t, err)
	require.Len(t, own, 1)
	require.Equal(t, mine.ID, own[0].ID)
	require.Nil(t, own[0].Connection.Admin, "no external id, config or URL")
	require.Equal(t, "dev_fake", own[0].Connection.Provider)

	_, err = e.svc.Get(e.ctx(), theirs.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = e.svc.ListMembers(e.ctx(), theirs.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
	v, err := e.svc.Get(e.ctx(), mine.ID)
	require.NoError(t, err)
	require.Nil(t, v.Connection.Admin)
}

func TestUpdate_VersionNameAndArchive(t *testing.T) {
	e := newEnv(t)
	a, b := e.inbox(t, "Ventas"), e.inbox(t, "Soporte")
	pw := func(v string) *string { return &v }

	v, err := e.svc.Update(e.ctx(), a.ID, 1, domain.Patch{Name: pw("Ventas 2")})
	require.NoError(t, err)
	require.EqualValues(t, 2, v.Version)

	_, err = e.svc.Update(e.ctx(), a.ID, 1, domain.Patch{Name: pw("Otra")})
	require.ErrorIs(t, err, domain.ErrVersionConflict)
	_, err = e.svc.Update(e.ctx(), a.ID, 2, domain.Patch{Name: pw("SOPORTE")})
	require.ErrorIs(t, err, domain.ErrNameTaken, "case insensitive, from the unique index")

	// Archiving frees the name.
	require.NoError(t, e.r.WithTenant(e.ctx(), func(ctx context.Context) error {
		_, err := postgres.Repo{}.Archive(ctx, e.tenant, b.ID, clock.System{}.Now())
		return err
	}))
	_, err = e.svc.Update(e.ctx(), a.ID, 2, domain.Patch{Name: pw("Soporte")})
	require.NoError(t, err)
	_, err = e.svc.Update(e.ctx(), b.ID, 1, domain.Patch{Name: pw("Nueva")})
	require.ErrorIs(t, err, domain.ErrArchived)
}

func TestMembers_AllOrNothingAndIdempotent(t *testing.T) {
	e := newEnv(t)
	in := e.inbox(t, "Ventas")
	a, b := id.New(), id.New()
	e.user(t, a, "agent")
	e.user(t, b, "supervisor")
	stranger := id.New()
	_, err := e.d.Pool.Exec(context.Background(), `INSERT INTO users (id, email, display_name) VALUES ($1, $2, 'S')`, stranger, stranger.String()+"@example.com")
	require.NoError(t, err)

	_, err = e.svc.AddMembers(e.ctx(), in.ID, []uuid.UUID{a, stranger})
	require.ErrorIs(t, err, domain.ErrInvalidMember, "a user who is not in the company")
	got, err := e.svc.ListMembers(e.ctx(), in.ID)
	require.NoError(t, err)
	require.Empty(t, got, "the valid one was not added either")

	got, err = e.svc.AddMembers(e.ctx(), in.ID, []uuid.UUID{a, b, a})
	require.NoError(t, err)
	require.Len(t, got, 2)
	got, err = e.svc.AddMembers(e.ctx(), in.ID, []uuid.UUID{a})
	require.NoError(t, err)
	require.Len(t, got, 2, "adding again changes nothing")

	require.NoError(t, e.svc.RemoveMember(e.ctx(), in.ID, a))
	require.NoError(t, e.svc.RemoveMember(e.ctx(), in.ID, a))

	// Leaving the company removes the person from every inbox (the composite foreign key).
	_, err = e.d.Pool.Exec(context.Background(), `DELETE FROM memberships WHERE tenant_id = $1 AND user_id = $2`, e.tenant, b)
	require.NoError(t, err)
	got, err = e.svc.ListMembers(e.ctx(), in.ID)
	require.NoError(t, err)
	require.Empty(t, got)
}

func TestPublicAPI_AgainstTheDatabase(t *testing.T) {
	e := newEnv(t)
	in := e.inbox(t, "Ventas")
	agent := id.New()
	e.user(t, agent, "agent")
	_, err := e.svc.AddMembers(e.ctx(), in.ID, []uuid.UUID{agent})
	require.NoError(t, err)

	require.NoError(t, e.r.WithTenant(e.ctx(), func(ctx context.Context) error {
		got, err := e.svc.ByConnection(ctx, in.ConnectionID)
		require.NoError(t, err)
		require.Equal(t, in.ID, got.ID)
		yes, _ := e.svc.IsMember(ctx, in.ID, agent)
		no, _ := e.svc.IsMember(ctx, in.ID, e.admin)
		require.True(t, yes)
		require.False(t, no, "the admin was not added")
		ids, err := e.svc.MemberUserIDs(ctx, in.ID)
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{agent}, ids)
		pol, err := e.svc.Policy(ctx, in.ID)
		require.NoError(t, err)
		require.Equal(t, domain.Policy{ReplyPolicy: domain.ReplyOpen, ReopenWindowDays: 7}, pol)
		return nil
	}))

	// Another company cannot read this inbox even knowing its id.
	other := tenancy.WithTenantID(context.Background(), id.New())
	err = e.r.WithTenant(other, func(ctx context.Context) error {
		_, err := e.svc.GetInbox(ctx, in.ID)
		return err
	})
	require.ErrorIs(t, err, domain.ErrNotFound)
}
