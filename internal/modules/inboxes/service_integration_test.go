//go:build integration

package inboxes_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"log/slog"
	"testing"
	"time"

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

// LockTenantTx does what the tenancy module does: lock the company row until the
// transaction ends. The concurrency tests rely on it for the limit of inboxes.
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
	logger *slog.Logger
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

	e := env{logger: logger, d: d, conns: conns, r: tx.NewRunner(d.AppPool, logger), tenant: id.New(), admin: id.New()}
	ctx := context.Background()
	_, err = d.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'C')`, e.tenant)
	require.NoError(t, err)
	e.user(t, e.admin, "admin")
	e.auth = &authStub{actor: app.Actor{TenantID: e.tenant, UserID: e.admin, Admin: true}}
	e.svc = app.NewService(app.Deps{
		Auth: e.auth, Tx: e.r, Repo: postgres.Repo{}, Tenants: tenantsStub{}, Users: usersStub{}, Connections: conns,
		Limiter: allowAll{}, Clock: clock.System{}, IDs: id.Random{}, Logger: logger,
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

type allowAll struct{}

func (allowAll) Allow(context.Context, string, string) (bool, time.Duration) { return true, 0 }

func create(account, name string) app.CreateInput {
	return app.CreateInput{Provider: "dev_fake", Config: map[string]string{"account": account}, Credentials: map[string]string{"token": "t"}, Name: name}
}

func (e env) count(t *testing.T, table string) int {
	t.Helper()
	var n int
	require.NoError(t, e.d.Pool.QueryRow(context.Background(), `SELECT count(*) FROM `+table).Scan(&n))
	return n
}

func TestCreate_StoresTheConnectionAndTheInboxTogether(t *testing.T) {
	e := newEnv(t)
	agent := id.New()
	e.user(t, agent, "agent")
	in := create("acct-1", "Ventas")
	in.MemberIDs = []uuid.UUID{agent}
	v, err := e.svc.Create(e.ctx(), in)
	require.NoError(t, err)
	require.Equal(t, 1, v.MemberCount)
	require.Equal(t, "acct-1", v.Connection.Admin.ExternalID)
	require.Regexp(t, `^https://app\.example\.com/webhooks/dev_fake/`, *v.Connection.Admin.WebhookURL)
	require.Equal(t, 1, e.count(t, "channel_connections"))
	require.Equal(t, 1, e.count(t, "inboxes"))
}

func TestCreate_ANameTakenUndoesTheConnectionToo(t *testing.T) {
	e := newEnv(t)
	_, err := e.svc.Create(e.ctx(), create("acct-1", "Ventas"))
	require.NoError(t, err)

	_, err = e.svc.Create(e.ctx(), create("acct-2", "ventas"))
	require.ErrorIs(t, err, domain.ErrNameTaken)
	require.Equal(t, 1, e.count(t, "channel_connections"), "the second connection was rolled back with the inbox")
	require.Equal(t, 1, e.count(t, "inboxes"))

	// The account of the failed attempt is free: it connects with another name.
	_, err = e.svc.Create(e.ctx(), create("acct-2", "Soporte"))
	require.NoError(t, err)
}

func TestCreate_AccountConflicts(t *testing.T) {
	e := newEnv(t)
	first, err := e.svc.Create(e.ctx(), create("shared", "Ventas"))
	require.NoError(t, err)

	// The same company: it is told which inbox has the account.
	_, err = e.svc.Create(e.ctx(), create("shared", "Otra"))
	var already *domain.AlreadyConnectedError
	require.ErrorAs(t, err, &already)
	require.Equal(t, first.ID, already.InboxID)

	// Another company: a fixed answer, nothing about who has it.
	other := newEnv2(t, e)
	_, err = other.svc.Create(other.ctx(), create("shared", "Mi bandeja"))
	require.ErrorIs(t, err, domain.ErrExternalIDInUse)
	require.NotErrorAs(t, err, &already)
	require.Equal(t, 1, other.count(t, "channel_connections"), "only the first company's connection exists")
}

// newEnv2 adds a second company to the same database and modules.
func newEnv2(t *testing.T, e env) env {
	t.Helper()
	o := e
	o.tenant, o.admin = id.New(), id.New()
	_, err := e.d.Pool.Exec(context.Background(), `INSERT INTO tenants (id, name) VALUES ($1, 'Other')`, o.tenant)
	require.NoError(t, err)
	o.user(t, o.admin, "admin")
	o.auth = &authStub{actor: app.Actor{TenantID: o.tenant, UserID: o.admin, Admin: true}}
	o.svc = app.NewService(app.Deps{
		Auth: o.auth, Tx: e.r, Repo: postgres.Repo{}, Tenants: tenantsStub{}, Users: usersStub{}, Connections: e.conns,
		Limiter: allowAll{}, Clock: clock.System{}, IDs: id.Random{}, Logger: e.logger,
	})
	return o
}

func TestArchive_FreesTheAccountAndTheName(t *testing.T) {
	e := newEnv(t)
	v, err := e.svc.Create(e.ctx(), create("acct-1", "Ventas"))
	require.NoError(t, err)
	require.NoError(t, e.svc.Archive(e.ctx(), v.ID))
	require.NoError(t, e.svc.Archive(e.ctx(), v.ID), "idempotent")

	// The connection row stays, disconnected, with no secrets.
	var status string
	var enc []byte
	require.NoError(t, e.d.Pool.QueryRow(context.Background(), `SELECT status, credentials_enc FROM channel_connections WHERE id = $1`, v.ConnectionID).Scan(&status, &enc))
	require.Equal(t, "disconnected", status)
	require.Nil(t, enc)

	// Account and name are free again, in this company and in another.
	_, err = e.svc.Create(e.ctx(), create("acct-1", "Ventas"))
	require.NoError(t, err)

	_, err = e.svc.Reconnect(e.ctx(), v.ID, app.ReconnectInput{Config: map[string]string{"account": "acct-1"}, Credentials: map[string]string{"token": "t"}})
	require.ErrorIs(t, err, domain.ErrArchived, "an archived inbox is not reconnected")
}

func TestReconnect_LosingTheAccountLeavesTheInboxDisconnected(t *testing.T) {
	e := newEnv(t)
	v, err := e.svc.Create(e.ctx(), create("contested", "Ventas"))
	require.NoError(t, err)
	require.NoError(t, e.svc.Disconnect(e.ctx(), v.ID))

	other := newEnv2(t, e)
	_, err = other.svc.Create(other.ctx(), create("contested", "Suya"))
	require.NoError(t, err)

	_, err = e.svc.Reconnect(e.ctx(), v.ID, app.ReconnectInput{Config: map[string]string{"account": "contested"}, Credentials: map[string]string{"token": "t"}})
	require.ErrorIs(t, err, domain.ErrExternalIDInUse)
	got, err := e.svc.Get(e.ctx(), v.ID)
	require.NoError(t, err)
	require.Equal(t, "disconnected", got.Connection.Status, "nothing changed")
}

func TestReconnect_RotatesTheWebhookURL(t *testing.T) {
	e := newEnv(t)
	v, err := e.svc.Create(e.ctx(), create("acct-1", "Ventas"))
	require.NoError(t, err)
	oldURL := *v.Connection.Admin.WebhookURL
	require.NoError(t, e.svc.Disconnect(e.ctx(), v.ID))

	got, err := e.svc.Get(e.ctx(), v.ID)
	require.NoError(t, err)
	require.Nil(t, got.Connection.Admin.WebhookURL, "no URL while disconnected")

	// A different account is refused; the same one is accepted with a new URL.
	_, err = e.svc.Reconnect(e.ctx(), v.ID, app.ReconnectInput{Config: map[string]string{"account": "other"}, Credentials: map[string]string{"token": "t"}})
	require.ErrorIs(t, err, domain.ErrExternalIDMismatch)
	re, err := e.svc.Reconnect(e.ctx(), v.ID, app.ReconnectInput{Config: map[string]string{"account": "acct-1"}, Credentials: map[string]string{"token": "t2"}})
	require.NoError(t, err)
	require.NotEqual(t, oldURL, *re.Connection.Admin.WebhookURL)
	_, err = e.svc.Reconnect(e.ctx(), v.ID, app.ReconnectInput{Config: map[string]string{"account": "acct-1"}, Credentials: map[string]string{"token": "t3"}})
	require.ErrorIs(t, err, domain.ErrAlreadyActive)
}

func TestCreate_ProviderRejectionStoresNothing(t *testing.T) {
	e := newEnv(t)
	in := create("acct-1", "Ventas")
	in.Credentials = map[string]string{"token": "invalid"}
	_, err := e.svc.Create(e.ctx(), in)
	require.ErrorIs(t, err, domain.ErrCredentialsRejected)
	in.Credentials = map[string]string{"token": "down"}
	_, err = e.svc.Create(e.ctx(), in)
	require.ErrorIs(t, err, domain.ErrProviderUnavailable)
	require.Zero(t, e.count(t, "channel_connections"))
	require.Zero(t, e.count(t, "inboxes"))
}
