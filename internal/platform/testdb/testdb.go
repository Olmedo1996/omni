// Package testdb starts a disposable PostgreSQL (Testcontainers) for integration tests.
//
// Like production, a migrated database has two users: the owner of the tables ("omni",
// used by migrations and by tests that prepare data) and the application user
// ("omni_api", member of the omni_app role), which is what the code under test should
// use: it has no owner rights, so row level security applies to it.
package testdb

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/Olmedo1996/omni/internal/platform/db"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/migrate"
)

// Image is the same PostgreSQL image as docker-compose.yml.
const Image = "pgvector/pgvector:0.8.7-pg18-trixie"

// Application user created by NewMigrated (same values as scripts/db/create-app-user.sh).
const (
	AppUser     = "omni_api"
	AppPassword = "omni_api"
)

// DB is a running test database.
type DB struct {
	// URL and Pool connect as the owner of the tables (superuser in the container).
	URL  string
	Pool *pgxpool.Pool
	// AppURL and AppPool connect as the application user. Only set by NewMigrated.
	AppURL    string
	AppPool   *pgxpool.Pool
	Container *postgres.PostgresContainer
}

// New starts an empty database (no migrations). It is removed when the test ends.
func New(t testing.TB) *DB {
	t.Helper()
	ctx := context.Background()
	if admin := os.Getenv("OMNI_TEST_PG_URL"); admin != "" {
		return newOnServer(t, admin)
	}
	ctr, err := postgres.Run(ctx, Image,
		postgres.WithDatabase("omni"),
		postgres.WithUsername("omni"),
		postgres.WithPassword("omni"),
		postgres.BasicWaitStrategies(),
	)
	testcontainers.CleanupContainer(t, ctr)
	if err != nil {
		t.Fatalf("testdb: start postgres: %v", err)
	}
	u, err := ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("testdb: connection string: %v", err)
	}
	return &DB{URL: u, Pool: open(t, u), Container: ctr}
}

// NewMigrated starts a database with every migration applied (goose and River, as the
// owner) and the
// application user created.
func NewMigrated(t testing.TB) *DB {
	t.Helper()
	d := New(t)
	// Same steps as `omni migrate up`: goose, then River.
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := migrate.Up(context.Background(), d.Pool, logger); err != nil {
		t.Fatalf("testdb: migrate: %v", err)
	}
	if err := jobs.Migrate(context.Background(), d.Pool, logger); err != nil {
		t.Fatalf("testdb: river migrate: %v", err)
	}
	d.AppURL = CreateAppUser(t, d)
	d.AppPool = open(t, d.AppURL)
	return d
}

// CreateAppUser creates the application user as a member of omni_app (which a
// migration creates) and returns its connection URL. It is idempotent.
func CreateAppUser(t testing.TB, d *DB) string {
	t.Helper()
	ctx := context.Background()
	stmts := []string{
		`CREATE ROLE ` + AppUser + ` LOGIN PASSWORD '` + AppPassword + `' NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE`,
		`GRANT omni_app TO ` + AppUser,
	}
	var exists bool
	if err := d.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = $1)`, AppUser).Scan(&exists); err != nil {
		t.Fatalf("testdb: app user: %v", err)
	}
	if exists {
		stmts = stmts[1:]
	}
	for _, s := range stmts {
		if _, err := d.Pool.Exec(ctx, s); err != nil {
			t.Fatalf("testdb: app user: %v", err)
		}
	}
	u, err := url.Parse(d.URL)
	if err != nil {
		t.Fatalf("testdb: parse url: %v", err)
	}
	u.User = url.UserPassword(AppUser, AppPassword)
	return u.String()
}

func open(t testing.TB, u string) *pgxpool.Pool {
	t.Helper()
	pool, err := db.Open(context.Background(), u)
	if err != nil {
		t.Fatalf("testdb: open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

var dbSeq atomic.Int64

// newOnServer is the Docker-free path: when OMNI_TEST_PG_URL points to a superuser
// connection of a running PostgreSQL, every test gets its own database there. It is meant
// for machines without Docker; CI keeps using Testcontainers.
func newOnServer(t testing.TB, adminURL string) *DB {
	t.Helper()
	ctx := context.Background()
	name := fmt.Sprintf("omni_t_%d_%d", os.Getpid(), dbSeq.Add(1))
	admin, err := db.Open(ctx, adminURL)
	if err != nil {
		t.Fatalf("testdb: open admin: %v", err)
	}
	if _, err := admin.Exec(ctx, `CREATE DATABASE `+name); err != nil {
		admin.Close()
		t.Fatalf("testdb: create database: %v", err)
	}
	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatalf("testdb: parse url: %v", err)
	}
	u.Path = "/" + name
	pool := open(t, u.String())
	t.Cleanup(func() {
		pool.Close()
		_, _ = admin.Exec(ctx, `DROP DATABASE IF EXISTS `+name+` WITH (FORCE)`)
		admin.Close()
	})
	return &DB{URL: u.String(), Pool: pool}
}
