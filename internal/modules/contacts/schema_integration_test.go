//go:build integration

package contacts_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/testdb"
)

// Schema of spec 0007 §8.1: the constraints, RLS and privileges that make the contact
// invariants true no matter what the application does.

type schemaWorld struct {
	d        *testdb.DB
	tenantA  uuid.UUID
	tenantB  uuid.UUID
	userA    uuid.UUID
	contactA uuid.UUID
}

func newSchemaWorld(t *testing.T) *schemaWorld {
	t.Helper()
	ctx := context.Background()
	w := &schemaWorld{d: testdb.NewMigrated(t), tenantA: uuid.New(), tenantB: uuid.New(), userA: uuid.New(), contactA: uuid.New()}
	for _, id := range []uuid.UUID{w.tenantA, w.tenantB} {
		_, err := w.d.Pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'T')`, id)
		require.NoError(t, err)
	}
	_, err := w.d.Pool.Exec(ctx, `INSERT INTO users (id, email, display_name) VALUES ($1, 'u@example.com', 'U')`, w.userA)
	require.NoError(t, err)
	w.inTenant(t, w.tenantA, func(tx pgx.Tx) {
		_, err := tx.Exec(ctx, `INSERT INTO contacts (id, tenant_id, name, email, phone) VALUES ($1, $2, 'Ana', 'ana@example.com', '+34600123456')`, w.contactA, w.tenantA)
		require.NoError(t, err)
	})
	return w
}

// inTenant runs fn in a transaction of the application user with app.tenant_id set, as
// tx.WithTenant does, and rolls it back.
func (w *schemaWorld) inTenant(t *testing.T, tenant uuid.UUID, fn func(tx pgx.Tx)) {
	t.Helper()
	ctx := context.Background()
	tx, err := w.d.AppPool.Begin(ctx)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenant.String())
	require.NoError(t, err)
	fn(tx)
	if err := tx.Commit(ctx); err != nil {
		require.NoError(t, tx.Rollback(ctx))
	}
}

// expectPG runs the statement in its own transaction and requires a PostgreSQL error code.
func (w *schemaWorld) expectPG(t *testing.T, tenant uuid.UUID, code, sql string, args ...any) {
	t.Helper()
	ctx := context.Background()
	tx, err := w.d.AppPool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenant.String())
	require.NoError(t, err)
	_, err = tx.Exec(ctx, sql, args...)
	var pgErr *pgconn.PgError
	require.True(t, errors.As(err, &pgErr), "want PostgreSQL error %s for %q, got %v", code, sql, err)
	require.Equal(t, code, pgErr.Code, "%s: %s", sql, pgErr.Message)
}

const (
	uniqueViolation = "23505"
	checkViolation  = "23514"
	fkViolation     = "23503"
	noPrivilege     = "42501"
)

func TestSchema_ContactConstraints(t *testing.T) {
	w := newSchemaWorld(t)
	ins := `INSERT INTO contacts (id, tenant_id, name, email, phone, erased_at, deleted_at, blocked_at, blocked_by) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`
	id := func() uuid.UUID { return uuid.New() }
	now := "2026-12-12T10:00:00Z"
	cases := []struct {
		name string
		code string
		args []any
	}{
		{"same email in the same tenant", uniqueViolation, []any{id(), w.tenantA, nil, "ana@example.com", nil, nil, nil, nil, nil}},
		{"same phone in the same tenant", uniqueViolation, []any{id(), w.tenantA, nil, nil, "+34600123456", nil, nil, nil, nil}},
		{"email with uppercase", checkViolation, []any{id(), w.tenantA, nil, "Bob@example.com", nil, nil, nil, nil, nil}},
		{"email that is not ASCII", checkViolation, []any{id(), w.tenantA, nil, "josé@example.com", nil, nil, nil, nil, nil}},
		{"email with a space", checkViolation, []any{id(), w.tenantA, nil, "a b@example.com", nil, nil, nil, nil, nil}},
		{"phone without plus", checkViolation, []any{id(), w.tenantA, nil, nil, "34600123456", nil, nil, nil, nil}},
		{"phone with separators", checkViolation, []any{id(), w.tenantA, nil, nil, "+34 600 123 456", nil, nil, nil, nil}},
		{"phone too long", checkViolation, []any{id(), w.tenantA, nil, nil, "+1234567890123456", nil, nil, nil, nil}},
		{"empty name", checkViolation, []any{id(), w.tenantA, "", nil, nil, nil, nil, nil, nil}},
		{"name over 200 characters", checkViolation, []any{id(), w.tenantA, strings.Repeat("a", 201), nil, nil, nil, nil, nil, nil}},
		{"erased contact that keeps its name", checkViolation, []any{id(), w.tenantA, "Ana", nil, nil, now, now, nil, nil}},
		{"erased contact that is not deleted", checkViolation, []any{id(), w.tenantA, nil, nil, nil, now, nil, nil, nil}},
		{"erased contact that stays blocked", checkViolation, []any{id(), w.tenantA, nil, nil, nil, now, now, now, w.userA}},
		{"blocked without who blocked", checkViolation, []any{id(), w.tenantA, nil, nil, nil, nil, nil, now, nil}},
		{"blocked by a user that does not exist", fkViolation, []any{id(), w.tenantA, nil, nil, nil, nil, nil, now, uuid.New()}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { w.expectPG(t, w.tenantA, c.code, ins, c.args...) })
	}

	t.Run("contact of a tenant that does not exist", func(t *testing.T) {
		ghost := uuid.New() // RLS lets it through (the setting matches); the foreign key says no
		w.expectPG(t, ghost, fkViolation, ins, id(), ghost, nil, nil, nil, nil, nil, nil, nil)
	})

	t.Run("the same email in another tenant is fine, and so are many contacts without email", func(t *testing.T) {
		w.inTenant(t, w.tenantB, func(tx pgx.Tx) {
			ctx := context.Background()
			for _, email := range []any{"ana@example.com", nil, nil} {
				_, err := tx.Exec(ctx, ins, uuid.New(), w.tenantB, nil, email, nil, nil, nil, nil, nil)
				require.NoError(t, err)
			}
		})
	})
}

func TestSchema_RowLevelSecurityIsolatesTenants(t *testing.T) {
	w := newSchemaWorld(t)
	w.inTenant(t, w.tenantB, func(tx pgx.Tx) {
		var n int
		require.NoError(t, tx.QueryRow(context.Background(), `SELECT count(*) FROM contacts`).Scan(&n))
		require.Zero(t, n, "tenant B sees no contact of tenant A")
	})
	// A row of another tenant cannot be inserted either.
	w.expectPG(t, w.tenantB, "42501", `INSERT INTO contacts (id, tenant_id) VALUES ($1, $2)`, uuid.New(), w.tenantA)
}

func TestSchema_NotesAndEventsFollowTheirContact(t *testing.T) {
	w := newSchemaWorld(t)
	// A note of tenant B cannot point at a contact of tenant A (composite foreign key).
	w.expectPG(t, w.tenantB, fkViolation,
		`INSERT INTO contact_notes (id, tenant_id, contact_id, author_user_id, body) VALUES ($1, $2, $3, $4, 'x')`,
		uuid.New(), w.tenantB, w.contactA, w.userA)
	w.expectPG(t, w.tenantB, fkViolation,
		`INSERT INTO contact_events (id, tenant_id, contact_id, kind) VALUES ($1, $2, $3, 'created')`,
		uuid.New(), w.tenantB, w.contactA)

	w.expectPG(t, w.tenantA, checkViolation,
		`INSERT INTO contact_notes (id, tenant_id, contact_id, author_user_id, body) VALUES ($1, $2, $3, $4, '')`,
		uuid.New(), w.tenantA, w.contactA, w.userA)
	w.expectPG(t, w.tenantA, checkViolation,
		`INSERT INTO contact_events (id, tenant_id, contact_id, kind) VALUES ($1, $2, $3, 'invented')`,
		uuid.New(), w.tenantA, w.contactA)
}

func TestSchema_ContactEventsAreAppendOnly(t *testing.T) {
	w := newSchemaWorld(t)
	eventID := uuid.New()
	w.inTenant(t, w.tenantA, func(tx pgx.Tx) {
		_, err := tx.Exec(context.Background(),
			`INSERT INTO contact_events (id, tenant_id, contact_id, kind, fields, actor_user_id) VALUES ($1, $2, $3, 'updated', ARRAY['email'], $4)`,
			eventID, w.tenantA, w.contactA, w.userA)
		require.NoError(t, err)
	})
	w.expectPG(t, w.tenantA, noPrivilege, `UPDATE contact_events SET kind = 'created' WHERE id = $1`, eventID)
	w.expectPG(t, w.tenantA, noPrivilege, `DELETE FROM contact_events WHERE id = $1`, eventID)
}

func TestSchema_TrigramExtensionIsInstalled(t *testing.T) {
	w := newSchemaWorld(t)
	var n int
	require.NoError(t, w.d.Pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_extension WHERE extname = 'pg_trgm'`).Scan(&n))
	require.Equal(t, 1, n)
}

// addConnection inserts a disconnected channel connection (spec 0008) with the owner role
// and returns its id: identities only need the row to exist.
func (w *schemaWorld) addConnection(t *testing.T, tenant uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := w.d.Pool.Exec(context.Background(),
		`INSERT INTO channel_connections (id, tenant_id, provider, external_id, status, connected_at, disconnected_at)
		 VALUES ($1, $2, 'dev_fake', $3, 'disconnected', now(), now())`, id, tenant, "acct-"+id.String())
	require.NoError(t, err)
	return id
}

const insertIdentity = `INSERT INTO contact_identities (id, tenant_id, contact_id, connection_id, external_id) VALUES ($1, $2, $3, $4, $5)`

func TestSchema_IdentitiesAreUniquePerConnectionAndExternalID(t *testing.T) {
	w := newSchemaWorld(t)
	connA, connB := w.addConnection(t, w.tenantA), w.addConnection(t, w.tenantB)
	ctx := context.Background()

	w.inTenant(t, w.tenantA, func(tx pgx.Tx) {
		_, err := tx.Exec(ctx, insertIdentity, uuid.New(), w.tenantA, w.contactA, connA, "34600123456")
		require.NoError(t, err)
		// ON CONFLICT DO NOTHING is how ingestion loses a race: no row, no error.
		tag, err := tx.Exec(ctx, `INSERT INTO contact_identities (id, tenant_id, contact_id, connection_id, external_id)
			VALUES ($1, $2, $3, $4, $5) ON CONFLICT (tenant_id, connection_id, external_id) DO NOTHING`,
			uuid.New(), w.tenantA, w.contactA, connA, "34600123456")
		require.NoError(t, err)
		require.Zero(t, tag.RowsAffected())
	})
	w.expectPG(t, w.tenantA, uniqueViolation, insertIdentity, uuid.New(), w.tenantA, w.contactA, connA, "34600123456")

	// The same external id in another company is another identity: nothing collides.
	contactB := uuid.New()
	w.inTenant(t, w.tenantB, func(tx pgx.Tx) {
		_, err := tx.Exec(ctx, `INSERT INTO contacts (id, tenant_id) VALUES ($1, $2)`, contactB, w.tenantB)
		require.NoError(t, err)
		_, err = tx.Exec(ctx, insertIdentity, uuid.New(), w.tenantB, contactB, connB, "34600123456")
		require.NoError(t, err)
	})
}

func TestSchema_IdentitiesCannotCrossCompanies(t *testing.T) {
	w := newSchemaWorld(t)
	connA, connB := w.addConnection(t, w.tenantA), w.addConnection(t, w.tenantB)
	contactB := uuid.New()
	w.inTenant(t, w.tenantB, func(tx pgx.Tx) {
		_, err := tx.Exec(context.Background(), `INSERT INTO contacts (id, tenant_id) VALUES ($1, $2)`, contactB, w.tenantB)
		require.NoError(t, err)
	})

	// A connection of another company, and a contact of another company.
	w.expectPG(t, w.tenantB, fkViolation, insertIdentity, uuid.New(), w.tenantB, contactB, connA, "x")
	w.expectPG(t, w.tenantB, fkViolation, insertIdentity, uuid.New(), w.tenantB, w.contactA, connB, "x")
	// A row written for another company is rejected by row level security.
	w.expectPG(t, w.tenantB, noPrivilege, insertIdentity, uuid.New(), w.tenantA, w.contactA, connA, "x")

	w.inTenant(t, w.tenantA, func(tx pgx.Tx) {
		_, err := tx.Exec(context.Background(), insertIdentity, uuid.New(), w.tenantA, w.contactA, connA, "a-only")
		require.NoError(t, err)
	})
	w.inTenant(t, w.tenantB, func(tx pgx.Tx) {
		var n int
		require.NoError(t, tx.QueryRow(context.Background(), `SELECT count(*) FROM contact_identities`).Scan(&n))
		require.Zero(t, n, "tenant B sees no identity of tenant A")
	})
}

func TestSchema_IdentityLengthAndConnectionDeletion(t *testing.T) {
	w := newSchemaWorld(t)
	connA := w.addConnection(t, w.tenantA)
	w.expectPG(t, w.tenantA, checkViolation, insertIdentity, uuid.New(), w.tenantA, w.contactA, connA, "")
	w.expectPG(t, w.tenantA, checkViolation, insertIdentity, uuid.New(), w.tenantA, w.contactA, connA, strings.Repeat("a", 256))

	w.inTenant(t, w.tenantA, func(tx pgx.Tx) {
		_, err := tx.Exec(context.Background(), insertIdentity, uuid.New(), w.tenantA, w.contactA, connA, strings.Repeat("a", 255))
		require.NoError(t, err)
	})
	// A connection that has identities cannot be deleted (ON DELETE RESTRICT), not even by the owner.
	_, err := w.d.Pool.Exec(context.Background(), `DELETE FROM channel_connections WHERE id = $1`, connA)
	var pgErr *pgconn.PgError
	require.True(t, errors.As(err, &pgErr))
	require.Equal(t, "23001", pgErr.Code, "restrict_violation: ON DELETE RESTRICT")
}
