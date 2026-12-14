//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// These tests check the schema of spec 0008 §8 as the application user, through tx, so
// row level security applies exactly as in production.

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

type env struct {
	d *testdb.DB
	r *tx.Runner
}

func newEnv(t *testing.T) env {
	t.Helper()
	d := testdb.NewMigrated(t)
	return env{d: d, r: tx.NewRunner(d.AppPool, discard)}
}

// company creates a company with one admin member and returns both ids.
func (e env) company(t *testing.T) (tenant, user uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	user, tenant = id.New(), id.New()
	_, err := e.d.Pool.Exec(ctx, `INSERT INTO users (id, email, display_name) VALUES ($1, $2, 'X')`, user, user.String()+"@example.com")
	require.NoError(t, err)
	_, err = e.d.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'C')`, tenant)
	require.NoError(t, err)
	_, err = e.d.Pool.Exec(ctx, `INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, 'admin')`, tenant, user)
	require.NoError(t, err)
	return tenant, user
}

// in runs fn as the application user inside the company.
func (e env) in(t *testing.T, tenant uuid.UUID, fn func(exec func(sql string, args ...any) (int64, error))) {
	t.Helper()
	err := e.r.WithTenant(tenancy.WithTenantID(context.Background(), tenant), func(ctx context.Context) error {
		db, err := tx.From(ctx)
		require.NoError(t, err)
		fn(func(sql string, args ...any) (int64, error) {
			tag, err := db.Exec(ctx, sql, args...)
			return tag.RowsAffected(), err
		})
		return nil
	})
	require.NoError(t, err)
}

// failsWith runs one statement that must fail with a PostgreSQL error code. A failed
// statement aborts its transaction, so each one gets its own.
func (e env) failsWith(t *testing.T, tenant uuid.UUID, code, sql string, args ...any) {
	t.Helper()
	err := e.r.WithTenant(tenancy.WithTenantID(context.Background(), tenant), func(ctx context.Context) error {
		db, err := tx.From(ctx)
		require.NoError(t, err)
		_, err = db.Exec(ctx, sql, args...)
		return err
	})
	var pgErr *pgconn.PgError
	require.True(t, errors.As(err, &pgErr), "want PostgreSQL error %s, got %v", code, err)
	require.Equal(t, code, pgErr.Code, pgErr.Message)
}

const insertActive = `INSERT INTO channel_connections
	(id, tenant_id, provider, external_id, status, credentials_enc, webhook_token_enc, webhook_token_hash, key_id, connected_at)
	VALUES ($1, $2, $3, $4, 'active', '\x01', '\x02', $5, 1, now())`

const insertActiveIfFree = insertActive + ` ON CONFLICT (provider, external_id) WHERE status = 'active' DO NOTHING`

const insertInbox = `INSERT INTO inboxes (id, tenant_id, connection_id, name) VALUES ($1, $2, $3, $4)`

func hash() []byte { return []byte(id.New().String()) }

func TestConnections_StateCheck(t *testing.T) {
	e := newEnv(t)
	tenant, _ := e.company(t)
	conn := id.New()
	e.in(t, tenant, func(exec func(string, ...any) (int64, error)) {
		_, err := exec(insertActive, conn, tenant, "pr", "x", hash())
		require.NoError(t, err)
	})

	// An active connection must have its credentials, token and key.
	e.failsWith(t, tenant, "23514", `INSERT INTO channel_connections (id, tenant_id, provider, external_id, status, connected_at)
		VALUES ($1, $2, 'pr', 'no-secrets', 'active', now())`, id.New(), tenant)
	// A disconnected one must have none of them, and say when it was disconnected.
	e.failsWith(t, tenant, "23514", `INSERT INTO channel_connections (id, tenant_id, provider, external_id, status, credentials_enc, disconnected_at)
		VALUES ($1, $2, 'pr', 'secrets-left', 'disconnected', '\x01', now())`, id.New(), tenant)
	e.failsWith(t, tenant, "23514", `UPDATE channel_connections SET status = 'disconnected' WHERE id = $1`, conn)
	// A well formed disconnection keeps connected_at and clears every secret.
	e.in(t, tenant, func(exec func(string, ...any) (int64, error)) {
		n, err := exec(`UPDATE channel_connections SET status = 'disconnected', credentials_enc = NULL, webhook_token_enc = NULL,
			webhook_token_hash = NULL, key_id = NULL, disconnected_at = now() WHERE id = $1`, conn)
		require.NoError(t, err)
		require.EqualValues(t, 1, n)
	})
	// The provider key has a fixed shape.
	e.failsWith(t, tenant, "23514", `INSERT INTO channel_connections (id, tenant_id, provider, external_id, status, disconnected_at)
		VALUES ($1, $2, 'Bad Provider', 'x', 'disconnected', now())`, id.New(), tenant)
}

// Spec 0021 §6: the webhook registration is all NULL (pending), registered with a time, or
// failed with a code and a time; nothing in between.
func TestConnections_WebhookStateShape(t *testing.T) {
	e := newEnv(t)
	tenant, _ := e.company(t)
	conn := id.New()
	e.in(t, tenant, func(exec func(string, ...any) (int64, error)) {
		_, err := exec(insertActive, conn, tenant, "telegram", "42", hash())
		require.NoError(t, err)
		n, err := exec(`UPDATE channel_connections SET webhook_state = 'registered', webhook_state_at = now() WHERE id = $1`, conn)
		require.NoError(t, err)
		require.EqualValues(t, 1, n)
		n, err = exec(`UPDATE channel_connections SET webhook_state = 'failed', webhook_state_code = 'url_rejected', webhook_state_at = now() WHERE id = $1`, conn)
		require.NoError(t, err)
		require.EqualValues(t, 1, n)
	})
	for _, set := range []string{
		`webhook_state = 'failed', webhook_state_code = NULL`,
		`webhook_state = 'registered', webhook_state_code = 'url_rejected'`,
		`webhook_state = NULL, webhook_state_code = NULL`,
		`webhook_state = 'registered', webhook_state_code = NULL, webhook_state_at = NULL`,
		`webhook_state = 'unknown'`,
		`webhook_state_code = 'Bad Code'`,
	} {
		t.Run(set, func(t *testing.T) {
			e.failsWith(t, tenant, "23514", `UPDATE channel_connections SET `+set+` WHERE id = $1`, conn)
		})
	}
}

func TestConnections_AnAccountIsActiveOnceInThePlatform(t *testing.T) {
	e := newEnv(t)
	a, _ := e.company(t)
	b, _ := e.company(t)
	first := id.New()

	e.in(t, a, func(exec func(string, ...any) (int64, error)) {
		n, err := exec(insertActiveIfFree, first, a, "whatsapp", "100200", hash())
		require.NoError(t, err)
		require.EqualValues(t, 1, n)
	})

	// Company B cannot see A's row (RLS), yet the unique index still sees it: DO NOTHING
	// reports zero rows and a plain insert fails with unique_violation.
	e.in(t, b, func(exec func(string, ...any) (int64, error)) {
		n, err := exec(insertActiveIfFree, id.New(), b, "whatsapp", "100200", hash())
		require.NoError(t, err)
		require.EqualValues(t, 0, n, "the account is taken by another company")
		n, err = exec(`SELECT 1 FROM channel_connections WHERE external_id = '100200'`)
		require.NoError(t, err)
		require.EqualValues(t, 0, n, "B cannot see A's connection")
	})
	e.failsWith(t, b, "23505", insertActive, id.New(), b, "whatsapp", "100200", hash())

	// The same external id of another provider is another account.
	e.in(t, b, func(exec func(string, ...any) (int64, error)) {
		n, err := exec(insertActiveIfFree, id.New(), b, "telegram", "100200", hash())
		require.NoError(t, err)
		require.EqualValues(t, 1, n)
	})

	// Disconnecting frees the account.
	e.in(t, a, func(exec func(string, ...any) (int64, error)) {
		n, err := exec(`UPDATE channel_connections SET status = 'disconnected', credentials_enc = NULL, webhook_token_enc = NULL,
			webhook_token_hash = NULL, key_id = NULL, disconnected_at = now() WHERE id = $1 AND status = 'active'`, first)
		require.NoError(t, err)
		require.EqualValues(t, 1, n)
	})
	e.in(t, b, func(exec func(string, ...any) (int64, error)) {
		n, err := exec(insertActiveIfFree, id.New(), b, "whatsapp", "100200", hash())
		require.NoError(t, err)
		require.EqualValues(t, 1, n)
	})
	// Reactivating the old one now collides.
	e.failsWith(t, a, "23505", `UPDATE channel_connections SET status = 'active', credentials_enc = '\x01', webhook_token_enc = '\x02',
		webhook_token_hash = $2, key_id = 1, disconnected_at = NULL, connected_at = now() WHERE id = $1`, first, hash())
}

func TestConnections_TheWebhookTokenHashIsUnique(t *testing.T) {
	e := newEnv(t)
	a, _ := e.company(t)
	same := hash()
	e.in(t, a, func(exec func(string, ...any) (int64, error)) {
		_, err := exec(insertActive, id.New(), a, "pr", "one", same)
		require.NoError(t, err)
	})
	e.failsWith(t, a, "23505", insertActive, id.New(), a, "pr", "two", same)
}

func TestInboxes_CompositeForeignKeysKeepCompaniesApart(t *testing.T) {
	e := newEnv(t)
	a, _ := e.company(t)
	b, _ := e.company(t)
	connB := id.New()
	e.in(t, b, func(exec func(string, ...any) (int64, error)) {
		_, err := exec(insertActive, connB, b, "pr", "of-b", hash())
		require.NoError(t, err)
	})

	// An inbox of A cannot point to the connection of B, even knowing its id.
	e.failsWith(t, a, "23503", insertInbox, id.New(), a, connB, "stolen")
}

func TestInboxes_OneConnectionOneInboxAndNamesAreUniqueWhileActive(t *testing.T) {
	e := newEnv(t)
	a, _ := e.company(t)
	conn1, conn2, conn3 := id.New(), id.New(), id.New()
	inbox1 := id.New()
	e.in(t, a, func(exec func(string, ...any) (int64, error)) {
		for i, c := range []uuid.UUID{conn1, conn2, conn3} {
			_, err := exec(insertActive, c, a, "pr", "acc"+string(rune('a'+i)), hash())
			require.NoError(t, err)
		}
		_, err := exec(insertInbox, inbox1, a, conn1, "Ventas")
		require.NoError(t, err)
	})

	e.failsWith(t, a, "23505", insertInbox, id.New(), a, conn1, "Otra") // a second inbox on the same connection
	e.failsWith(t, a, "23505", insertInbox, id.New(), a, conn2, "ventas")

	// Archiving frees the name.
	e.in(t, a, func(exec func(string, ...any) (int64, error)) {
		n, err := exec(`UPDATE inboxes SET archived_at = now() WHERE id = $1`, inbox1)
		require.NoError(t, err)
		require.EqualValues(t, 1, n)
		_, err = exec(insertInbox, id.New(), a, conn3, "VENTAS")
		require.NoError(t, err)
	})
}

func TestInboxes_SettingsAreBounded(t *testing.T) {
	e := newEnv(t)
	a, _ := e.company(t)
	conn := id.New()
	e.in(t, a, func(exec func(string, ...any) (int64, error)) {
		_, err := exec(insertActive, conn, a, "pr", "acc", hash())
		require.NoError(t, err)
	})
	for name, bad := range map[string][3]any{ // reply_policy, reopen_window_days, sender_name_style are set in turn
		"policy":   {"nobody", 7, "friendly"},
		"window":   {"open", 366, "friendly"},
		"negative": {"open", -1, "friendly"},
		"style":    {"open", 7, "loud"},
	} {
		t.Run(name, func(t *testing.T) {
			e.failsWith(t, a, "23514", `INSERT INTO inboxes (id, tenant_id, connection_id, name, reply_policy, reopen_window_days, sender_name_style)
				VALUES ($1, $2, $3, 'bad', $4, $5, $6)`, id.New(), a, conn, bad[0], bad[1], bad[2])
		})
	}
	for name, n := range map[string]string{"long name": "repeat('x', 101)", "empty name": "''"} {
		t.Run(name, func(t *testing.T) {
			e.failsWith(t, a, "23514", `INSERT INTO inboxes (id, tenant_id, connection_id, name) VALUES ($1, $2, $3, `+n+`)`, id.New(), a, conn)
		})
	}
	// Defaults of spec 0008 §5.
	e.in(t, a, func(exec func(string, ...any) (int64, error)) {
		_, err := exec(insertInbox, id.New(), a, conn, "Defaults")
		require.NoError(t, err)
	})
	var policy, style string
	var window int16
	require.NoError(t, e.d.Pool.QueryRow(context.Background(),
		`SELECT reply_policy, reopen_window_days, sender_name_style FROM inboxes WHERE name = 'Defaults'`).Scan(&policy, &window, &style))
	require.Equal(t, "open", policy)
	require.EqualValues(t, 7, window)
	require.Equal(t, "friendly", style)
}

func TestInboxMembers_FollowTheMembershipAndTheInbox(t *testing.T) {
	e := newEnv(t)
	a, admin := e.company(t)
	agent, other := id.New(), id.New()
	ctx := context.Background()
	for _, u := range []uuid.UUID{agent, other} {
		_, err := e.d.Pool.Exec(ctx, `INSERT INTO users (id, email, display_name) VALUES ($1, $2, 'X')`, u, u.String()+"@example.com")
		require.NoError(t, err)
	}
	_, err := e.d.Pool.Exec(ctx, `INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, 'agent')`, a, agent)
	require.NoError(t, err)
	conn, inbox := id.New(), id.New()
	e.in(t, a, func(exec func(string, ...any) (int64, error)) {
		_, err := exec(insertActive, conn, a, "pr", "acc", hash())
		require.NoError(t, err)
		_, err = exec(insertInbox, inbox, a, conn, "Soporte")
		require.NoError(t, err)
		for _, u := range []uuid.UUID{admin, agent} {
			_, err = exec(`INSERT INTO inbox_members (tenant_id, inbox_id, user_id) VALUES ($1, $2, $3)`, a, inbox, u)
			require.NoError(t, err)
		}
	})
	count := func() int {
		var n int
		require.NoError(t, e.d.Pool.QueryRow(ctx, `SELECT count(*) FROM inbox_members WHERE inbox_id = $1`, inbox).Scan(&n))
		return n
	}
	require.Equal(t, 2, count())

	// Someone who is not a member of the company cannot be an inbox member (the FK that
	// makes the 422 invalid_member race-free).
	e.failsWith(t, a, "23503", `INSERT INTO inbox_members (tenant_id, inbox_id, user_id) VALUES ($1, $2, $3)`, a, inbox, other)

	// The same member twice is one row.
	e.in(t, a, func(exec func(string, ...any) (int64, error)) {
		n, err := exec(`INSERT INTO inbox_members (tenant_id, inbox_id, user_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, a, inbox, agent)
		require.NoError(t, err)
		require.EqualValues(t, 0, n)
	})

	// Removing the membership (what tenancy does when someone leaves) removes their inbox
	// membership in the same statement, as the application user under FORCE RLS.
	e.in(t, a, func(exec func(string, ...any) (int64, error)) {
		n, err := exec(`DELETE FROM memberships WHERE tenant_id = $1 AND user_id = $2`, a, agent)
		require.NoError(t, err)
		require.EqualValues(t, 1, n)
	})
	require.Equal(t, 1, count(), "the cascade ran")
}

func TestRowsAreInvisibleToAnotherCompany(t *testing.T) {
	e := newEnv(t)
	a, _ := e.company(t)
	b, _ := e.company(t)
	conn, inbox := id.New(), id.New()
	e.in(t, a, func(exec func(string, ...any) (int64, error)) {
		_, err := exec(insertActive, conn, a, "pr", "acc", hash())
		require.NoError(t, err)
		_, err = exec(insertInbox, inbox, a, conn, "Mine")
		require.NoError(t, err)
	})
	e.in(t, b, func(exec func(string, ...any) (int64, error)) {
		for _, table := range []string{"channel_connections", "inboxes", "inbox_members"} {
			n, err := exec(`SELECT 1 FROM ` + table)
			require.NoError(t, err)
			require.EqualValues(t, 0, n, table)
		}
		n, err := exec(`UPDATE inboxes SET name = 'hijacked' WHERE id = $1`, inbox)
		require.NoError(t, err)
		require.EqualValues(t, 0, n)
	})
}
