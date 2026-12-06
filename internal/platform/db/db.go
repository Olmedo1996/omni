// Package db opens the PostgreSQL connection pool.
package db

import (
	"context"
	"errors"
	"fmt"
	"time"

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
		return nil, errors.New("db: invalid DATABASE_URL")
	}
	cfg.ConnConfig.ConnectTimeout = ConnectTimeout
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("db: create pool: %w", err)
	}
	return pool, nil
}

// Ping checks the database within PingTimeout.
func Ping(ctx context.Context, pool *pgxpool.Pool) error {
	ctx, cancel := context.WithTimeout(ctx, PingTimeout)
	defer cancel()
	return pool.Ping(ctx)
}
