package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
)

// migrateLockKey is the advisory lock key that serializes River migrations across
// processes ("omni_rvr" in ASCII).
const migrateLockKey int64 = 0x6f6d6e695f727672

// Migrate applies River's migrations with the owner of the tables and is a no-op when
// they are already applied. A session advisory lock, held on a dedicated connection,
// serializes concurrent migrators (two `omni migrate` at once apply them once); it is
// released when the connection closes, also if the process dies. River runs each
// migration in its own transaction: its MigrateTx (one transaction for all) is
// deprecated because some migrations cannot share one. The table privileges of the
// application role come from the default privileges of the omni_app migration, except
// river_migration, which Migrate revokes.
//
// Each process calls it once: concurrent calls over the same small pool could wait on
// the lock while holding every connection.
func Migrate(ctx context.Context, owner *pgxpool.Pool, logger *slog.Logger) error {
	m, err := rivermigrate.New(riverpgxv5.New(owner), nil)
	if err != nil {
		return fmt.Errorf("jobs: migrator: %w", err)
	}
	conn, err := owner.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("jobs: migrate lock connection: %w", err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrateLockKey); err != nil {
		return fmt.Errorf("jobs: migrate lock: %w", err)
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		if _, err := conn.Exec(unlockCtx, "SELECT pg_advisory_unlock($1)", migrateLockKey); err != nil {
			// Closing the connection releases the lock anyway.
			_ = conn.Conn().Close(unlockCtx)
		}
	}()

	res, err := m.Migrate(ctx, rivermigrate.DirectionUp, nil)
	if err != nil {
		return fmt.Errorf("jobs: migrate: %w", err)
	}
	// river_migration is created here, after the omni_app migration, so the default
	// privileges granted DML on it: the application never touches migration bookkeeping.
	if _, err := conn.Exec(ctx, `DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'omni_app') THEN
        REVOKE ALL ON river_migration FROM omni_app;
    END IF;
END
$$`); err != nil {
		return fmt.Errorf("jobs: revoke river_migration: %w", err)
	}
	for _, v := range res.Versions {
		logger.InfoContext(ctx, "river migration applied", slog.Int("version", v.Version), slog.String("name", v.Name))
	}
	logger.InfoContext(ctx, "river migrations up to date", slog.Int("applied", len(res.Versions)))
	return nil
}

// Version returns the latest applied River migration (0 if none).
func Version(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	m, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		return 0, fmt.Errorf("jobs: migrator: %w", err)
	}
	versions, err := m.ExistingVersions(ctx)
	if err != nil {
		return 0, fmt.Errorf("jobs: river versions: %w", err)
	}
	if len(versions) == 0 {
		return 0, nil
	}
	return versions[len(versions)-1].Version, nil
}
