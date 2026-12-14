//go:build integration

package integrations_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/modules/integrations/devprovider"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// These tests run the integrations module against PostgreSQL as the application user, so
// row level security and the unique indexes decide, exactly as in production.

type env struct {
	d    *testdb.DB
	r    *tx.Runner
	m    *integrations.Module
	keys *credcrypt.Keyring
}

func newEnv(t *testing.T) env {
	t.Helper()
	d := testdb.NewMigrated(t)
	keys, err := credcrypt.NewKeyring("1:" + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{3}, 32)))
	require.NoError(t, err)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	m := integrations.New(integrations.Deps{Pool: d.AppPool, Logger: logger, Keyring: keys, PublicURL: "https://app.example.com"})
	require.NoError(t, devprovider.Register(m))
	m.Freeze()
	return env{d: d, r: tx.NewRunner(d.AppPool, logger), m: m, keys: keys}
}

type company struct {
	id, admin uuid.UUID
}

func (e env) company(t *testing.T) company {
	t.Helper()
	c := company{id: id.New(), admin: id.New()}
	ctx := context.Background()
	_, err := e.d.Pool.Exec(ctx, `INSERT INTO users (id, email, display_name) VALUES ($1, $2, 'A')`, c.admin, c.admin.String()+"@example.com")
	require.NoError(t, err)
	_, err = e.d.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'C')`, c.id)
	require.NoError(t, err)
	return c
}

func (c company) ctx() context.Context { return tenancy.WithTenantID(context.Background(), c.id) }

// connect runs the three steps of creating a connection like the inboxes module does.
func (e env) connect(t *testing.T, c company, account, token string) (integrations.Connection, error) {
	t.Helper()
	p, err := e.m.Prepare(c.ctx(), "dev_fake", map[string]string{"account": account}, map[string]string{"token": token})
	if err != nil {
		return integrations.Connection{}, err
	}
	if p, err = e.m.Verify(c.ctx(), p); err != nil {
		return integrations.Connection{}, err
	}
	var conn integrations.Connection
	err = e.r.WithTenant(c.ctx(), func(ctx context.Context) error {
		var err error
		conn, err = e.m.ConnectTx(ctx, p, c.admin)
		return err
	})
	return conn, err
}

func TestConnect_StoresNoSecretInTheClear(t *testing.T) {
	e := newEnv(t)
	c := e.company(t)
	conn, err := e.connect(t, c, "Demo-One", "super-secret-token")
	require.NoError(t, err)
	require.Equal(t, "demo-one", conn.ExternalID)

	var dump string
	require.NoError(t, e.d.Pool.QueryRow(context.Background(), `SELECT row_to_json(x)::text FROM channel_connections x WHERE id = $1`, conn.ID).Scan(&dump))
	require.NotContains(t, dump, "super-secret-token")
	require.Contains(t, dump, "demo-one", "the account id and the non secret config are stored as they are")

	// A blob moved to another row of the same company does not open there.
	var blob []byte
	var key int16
	require.NoError(t, e.d.Pool.QueryRow(context.Background(), `SELECT credentials_enc, key_id FROM channel_connections WHERE id = $1`, conn.ID).Scan(&blob, &key))
	_, err = e.keys.Open(blob, credcrypt.AAD(c.id, conn.ID, "credentials"), key)
	require.NoError(t, err)
	_, err = e.keys.Open(blob, credcrypt.AAD(c.id, id.New(), "credentials"), key)
	require.ErrorIs(t, err, credcrypt.ErrDecrypt)
}

func TestConnect_AccountTakenInAnotherCompanyIsAFixedAnswer(t *testing.T) {
	e := newEnv(t)
	a, b := e.company(t), e.company(t)
	first, err := e.connect(t, a, "shared-account", "t1")
	require.NoError(t, err)

	// B's pre-check cannot see A's row: Prepare passes; the unique index rejects.
	_, err = e.connect(t, b, "shared-account", "t2")
	var inUse *integrations.AccountInUseError
	require.ErrorAs(t, err, &inUse)
	require.Equal(t, uuid.Nil, inUse.ConnectionID, "nothing about company A is revealed")

	// The same company gets the id of its own connection (from the pre-check).
	_, err = e.connect(t, a, "shared-account", "t3")
	require.ErrorAs(t, err, &inUse)
	require.Equal(t, first.ID, inUse.ConnectionID)

	// The failed insert left B's transaction usable and wrote nothing.
	var n int
	require.NoError(t, e.d.Pool.QueryRow(context.Background(), `SELECT count(*) FROM channel_connections WHERE tenant_id = $1`, b.id).Scan(&n))
	require.Zero(t, n)
}

func TestVerify_InsideATransactionFailsBeforeTheProvider(t *testing.T) {
	e := newEnv(t)
	c := e.company(t)
	p, err := e.m.Prepare(c.ctx(), "dev_fake", map[string]string{"account": "x1"}, map[string]string{"token": "ok"})
	require.NoError(t, err)
	err = e.r.WithTenant(c.ctx(), func(ctx context.Context) error { _, err := e.m.Verify(ctx, p); return err })
	require.ErrorContains(t, err, "inside a transaction")
}

func TestVerify_ProviderFailures(t *testing.T) {
	e := newEnv(t)
	c := e.company(t)
	for token, want := range map[string]error{"invalid": integrations.ErrRejected, "down": integrations.ErrUnavailable} {
		_, err := e.connect(t, c, "acct-"+token, token)
		require.ErrorIs(t, err, want, token)
	}
	var n int
	require.NoError(t, e.d.Pool.QueryRow(context.Background(), `SELECT count(*) FROM channel_connections`).Scan(&n))
	require.Zero(t, n, "a failed verification stores nothing")
}

func TestGet_OfAnotherCompanyDoesNotExist(t *testing.T) {
	e := newEnv(t)
	a, b := e.company(t), e.company(t)
	conn, err := e.connect(t, a, "mine", "t")
	require.NoError(t, err)

	read := func(c company) (got integrations.Connection, err error) {
		err = e.r.WithTenant(c.ctx(), func(ctx context.Context) error {
			got, err = e.m.Get(ctx, conn.ID)
			return err
		})
		return
	}
	got, err := read(a)
	require.NoError(t, err)
	require.Nil(t, got.Config)
	require.True(t, got.CredentialsSet)
	_, err = read(b)
	require.ErrorIs(t, err, integrations.ErrNotFound, fmt.Sprint(err))
}

func (e env) in(t *testing.T, c company, fn func(ctx context.Context) error) error {
	t.Helper()
	return e.r.WithTenant(c.ctx(), fn)
}

func TestDisconnectReconnect_ReusesTheRowAndRotatesTheToken(t *testing.T) {
	e := newEnv(t)
	c := e.company(t)
	conn, err := e.connect(t, c, "acct-a", "t1")
	require.NoError(t, err)

	var first integrations.Details
	require.NoError(t, e.in(t, c, func(ctx context.Context) error {
		var err error
		first, err = e.m.Details(ctx, conn.ID)
		return err
	}))
	require.NotEmpty(t, first.WebhookURL)

	require.NoError(t, e.in(t, c, func(ctx context.Context) error { return e.m.DisconnectTx(ctx, conn.ID) }))
	require.NoError(t, e.in(t, c, func(ctx context.Context) error { return e.m.DisconnectTx(ctx, conn.ID) }), "idempotent")
	var dump string
	require.NoError(t, e.d.Pool.QueryRow(context.Background(), `SELECT row_to_json(x)::text FROM channel_connections x WHERE id = $1`, conn.ID).Scan(&dump))
	require.NotContains(t, dump, `"credentials_enc":"\\x`)
	var enc []byte
	require.NoError(t, e.d.Pool.QueryRow(context.Background(), `SELECT credentials_enc FROM channel_connections WHERE id = $1`, conn.ID).Scan(&enc))
	require.Nil(t, enc, "the secrets are erased")

	p, err := e.m.Prepare(c.ctx(), "dev_fake", map[string]string{"account": "acct-a"}, map[string]string{"token": "t2"})
	require.NoError(t, err, "a disconnected account can be prepared again")
	require.NoError(t, e.in(t, c, func(ctx context.Context) error { _, err := e.m.ReconnectTx(ctx, conn.ID, p); return err }))

	var second integrations.Details
	require.NoError(t, e.in(t, c, func(ctx context.Context) error {
		var err error
		second, err = e.m.Details(ctx, conn.ID)
		return err
	}))
	require.Equal(t, conn.ID, second.ID)
	require.NotEqual(t, first.WebhookURL, second.WebhookURL, "reconnecting rotates the webhook token")

	// The old URL stops resolving and the new one works.
	oldTok := first.WebhookURL[len("https://app.example.com/webhooks/dev_fake/"):]
	newTok := second.WebhookURL[len("https://app.example.com/webhooks/dev_fake/"):]
	_, err = e.m.ResolveWebhook(context.Background(), oldTok)
	require.ErrorIs(t, err, integrations.ErrNotFound)
	got, err := e.m.ResolveWebhook(context.Background(), newTok)
	require.NoError(t, err)
	require.Equal(t, conn.ID, got.ID)
}

// The reconnection loses the race for the account: the savepoint keeps the transaction
// usable so the answer can name who holds it, and nothing changes.
func TestReconnect_AccountTakenMeanwhileUsesASavepoint(t *testing.T) {
	e := newEnv(t)
	a, b := e.company(t), e.company(t)
	conn, err := e.connect(t, a, "contested", "t1")
	require.NoError(t, err)
	require.NoError(t, e.in(t, a, func(ctx context.Context) error { return e.m.DisconnectTx(ctx, conn.ID) }))
	prepared, err := e.m.Prepare(a.ctx(), "dev_fake", map[string]string{"account": "contested"}, map[string]string{"token": "t2"})
	require.NoError(t, err)

	// Company B takes the free account.
	_, err = e.connect(t, b, "contested", "t3")
	require.NoError(t, err)

	err = e.in(t, a, func(ctx context.Context) error {
		_, err := e.m.ReconnectTx(ctx, conn.ID, prepared)
		var inUse *integrations.AccountInUseError
		require.ErrorAs(t, err, &inUse)
		require.Equal(t, uuid.Nil, inUse.ConnectionID, "another company: no id")
		// Still usable: this read would fail with "current transaction is aborted" otherwise.
		got, gerr := e.m.Get(ctx, conn.ID)
		require.NoError(t, gerr)
		require.Equal(t, integrations.StatusDisconnected, got.Status)
		return err // the caller rolls back
	})
	require.ErrorIs(t, err, integrations.ErrAccountInUse)
}

func TestReconnect_Refusals(t *testing.T) {
	e := newEnv(t)
	c := e.company(t)
	conn, err := e.connect(t, c, "acct-r", "t1")
	require.NoError(t, err)
	other, err := e.m.Prepare(c.ctx(), "dev_fake", map[string]string{"account": "acct-other"}, map[string]string{"token": "t"})
	require.NoError(t, err)

	err = e.in(t, c, func(ctx context.Context) error { _, err := e.m.ReconnectTx(ctx, conn.ID, other); return err })
	require.ErrorIs(t, err, integrations.ErrNotDisconnected)
	require.NoError(t, e.in(t, c, func(ctx context.Context) error { return e.m.DisconnectTx(ctx, conn.ID) }))
	err = e.in(t, c, func(ctx context.Context) error { _, err := e.m.ReconnectTx(ctx, conn.ID, other); return err })
	require.ErrorIs(t, err, integrations.ErrExternalIDMismatch)
}

func TestResolveWebhook_AcrossCompanies(t *testing.T) {
	e := newEnv(t)
	a, b := e.company(t), e.company(t)
	conn, err := e.connect(t, a, "acct-w", "t1")
	require.NoError(t, err)
	var d integrations.Details
	require.NoError(t, e.in(t, a, func(ctx context.Context) error {
		var err error
		d, err = e.m.Details(ctx, conn.ID)
		return err
	}))
	tok := d.WebhookURL[len("https://app.example.com/webhooks/dev_fake/"):]
	got, err := e.m.ResolveWebhook(context.Background(), tok)
	require.NoError(t, err)
	require.Equal(t, a.id, got.TenantID)

	// The same secret under another company's id does not resolve.
	raw, err := base64.RawURLEncoding.DecodeString(tok)
	require.NoError(t, err)
	copy(raw[:16], b.id[:])
	_, err = e.m.ResolveWebhook(context.Background(), base64.RawURLEncoding.EncodeToString(raw))
	require.ErrorIs(t, err, integrations.ErrNotFound)
}
