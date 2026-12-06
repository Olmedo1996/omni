//go:build integration

// Package testdb starts a disposable PostgreSQL (Testcontainers) for integration tests.
package testdb

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/Olmedo1996/omni/internal/platform/db"
	"github.com/Olmedo1996/omni/internal/platform/migrate"
)

// Image is the same PostgreSQL image as docker-compose.yml.
const Image = "pgvector/pgvector:0.8.7-pg18-trixie"

// DB is a running test database.
type DB struct {
	URL       string
	Pool      *pgxpool.Pool
	Container *postgres.PostgresContainer
}

// New starts an empty database (no migrations). It is removed when the test ends.
func New(t testing.TB) *DB {
	t.Helper()
	ctx := context.Background()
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
	url, err := ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("testdb: connection string: %v", err)
	}
	pool, err := db.Open(ctx, url)
	if err != nil {
		t.Fatalf("testdb: open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return &DB{URL: url, Pool: pool, Container: ctr}
}

// NewMigrated starts a database with every migration applied.
func NewMigrated(t testing.TB) *DB {
	t.Helper()
	d := New(t)
	if err := migrate.Up(context.Background(), d.Pool, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatalf("testdb: migrate: %v", err)
	}
	return d
}
