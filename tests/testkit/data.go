package testkit

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// User creates a confirmed user with Password through identity's API.
func (e *Env) User(email string) uuid.UUID {
	e.T.Helper()
	ctx := context.Background()
	p, err := e.Ident.PreparePassword(ctx, email, Password)
	require.NoError(e.T, err)
	var uid uuid.UUID
	require.NoError(e.T, tx.NewRunner(e.DB.AppPool, Discard).WithoutTenant(ctx, "test.user", func(ctx context.Context) error {
		uid, err = e.Ident.CreateUserTx(ctx, identity.NewUser{Email: email, DisplayName: strings.Split(email, "@")[0]}, p)
		return err
	}))
	return uid
}

// Person creates a confirmed user without password, for people who never log in: hashing
// a password costs CPU on purpose, and many hashes slow down the tests running alongside.
func (e *Env) Person(email string) uuid.UUID {
	e.T.Helper()
	uid := id.New()
	e.Exec(`INSERT INTO users (id, email, display_name, email_verified_at) VALUES ($1, $2, $3, now())`,
		uid, email, strings.Split(email, "@")[0])
	return uid
}

// Company creates a company with members (user id -> role) directly in the database, as
// the owner.
func (e *Env) Company(name string, members map[uuid.UUID]string) uuid.UUID {
	e.T.Helper()
	tid := id.New()
	e.Exec(`INSERT INTO tenants (id, name) VALUES ($1, $2)`, tid, name)
	for u, role := range members {
		e.Exec(`INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, $3)`, tid, u, role)
	}
	return tid
}

// Exec runs a statement as the owner of the tables (row level security does not apply).
func (e *Env) Exec(sql string, args ...any) {
	e.T.Helper()
	_, err := e.DB.Pool.Exec(context.Background(), sql, args...)
	require.NoError(e.T, err)
}

// Count runs a query that returns one number, as the owner of the tables.
func (e *Env) Count(sql string, args ...any) int {
	e.T.Helper()
	var n int
	require.NoError(e.T, e.DB.Pool.QueryRow(context.Background(), sql, args...).Scan(&n))
	return n
}
