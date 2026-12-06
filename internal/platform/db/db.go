// Package db opens the PostgreSQL connection pool, instrumented with OpenTelemetry
// (spans per query and pool metrics through the global providers of platform/observability).
package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ConnectTimeout bounds each new connection, so an unreachable host (packets dropped,
// not refused) fails startup in seconds instead of waiting for the OS TCP timeout.
const ConnectTimeout = 5 * time.Second

// PingTimeout bounds readiness checks so a dead database answers fast.
const PingTimeout = 2 * time.Second

// Open creates a pool. It does not connect yet: pgxpool connects lazily, so a
// process can start while the database is down and report it through /readyz.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		// The parse error can include the URL with its password: do not wrap it.
		return nil, errors.New("db: invalid database URL")
	}
	cfg.ConnConfig.ConnectTimeout = ConnectTimeout
	// One span per query with the SQL text and never its parameters (otelpgx records
	// them only with WithIncludeQueryParameters, which is not used).
	cfg.ConnConfig.Tracer = otelpgx.NewTracer()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("db: create pool: %w", err)
	}
	// Pool metrics (connections in use, idle, waits) for the global meter provider.
	if err := otelpgx.RecordStats(pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db: record pool stats: %w", err)
	}
	return pool, nil
}

// Ping checks the database within PingTimeout.
func Ping(ctx context.Context, pool *pgxpool.Pool) error {
	ctx, cancel := context.WithTimeout(ctx, PingTimeout)
	defer cancel()
	return pool.Ping(ctx)
}
