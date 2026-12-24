// Command omni is the single backend binary. Subcommands choose the process role (ADR-0019):
//
//	omni api                 serve the HTTP API (never migrates)
//	omni worker              work the background jobs (River), no HTTP
//	omni migrate up|status   apply or list the database migrations (goose, then River)
//	omni all                 migrate up, then serve the API and work jobs (development and small installs)
//	omni tenant create …     create a company whose admin is an existing user (spec 0004)
//	omni config check|secrets  validate the configuration, or print new secrets (spec 0025)
//	omni healthcheck         exit 0 when the API is ready (container healthcheck, spec 0025)
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/errgroup"

	"github.com/Olmedo1996/omni/internal/bootstrap"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/db"
	"github.com/Olmedo1996/omni/internal/platform/dbuser"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/logging"
	"github.com/Olmedo1996/omni/internal/platform/migrate"
	"github.com/Olmedo1996/omni/internal/platform/observability"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `usage: omni <command>

commands:
  api              serve the HTTP API (never migrates)
  worker           work the background jobs (no HTTP)
  migrate up       apply pending migrations
  migrate status   list migrations and their state
  all              migrate up, then serve the API and work jobs
  tenant create    create a company whose admin is an existing user (--help)
  mfa reset        turn off the two-step sign-in of an account that lost its app (--help)
  config check     validate the configuration of api, worker and migrate (--connect to test connections)
  config secrets   print new random secrets for a production .env
  healthcheck      exit 0 when the API answers on /readyz (container healthcheck)
  ops status       the checks of the installation: jobs, WAL archive and backups (--json)
  ops backup-done  record a backup.sh run (--ok or --failed, --bytes)
`

var errUsage = errors.New("usage")

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	if err != nil {
		if errors.Is(err, errUsage) {
			if len(os.Args) < 2 || (os.Args[1] != "tenant" && os.Args[1] != "mfa" && os.Args[1] != "config" && os.Args[1] != "healthcheck" && os.Args[1] != "ops") { // these print their own usage
				_, _ = fmt.Fprint(os.Stderr, usage)
			}
			os.Exit(2)
		}
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	switch args[0] {
	case "tenant":
		return tenantCreate(ctx, args[1:], stdout, stderr)
	case "mfa":
		return mfaReset(ctx, args[1:], stdout, stderr)
	case "config":
		return configCmd(ctx, args[1:], os.Getenv, stdout, stderr)
	case "healthcheck":
		return healthcheck(ctx, args[1:], os.Getenv, stderr)
	case "ops":
		return opsCmd(ctx, args[1:], stdout, stderr)
	}
	switch {
	case (args[0] == "api" || args[0] == "worker" || args[0] == "all") && len(args) == 1:
	case args[0] == "migrate" && len(args) == 2 && (args[1] == "up" || args[1] == "status"):
	default:
		return errUsage
	}
	role, err := config.ParseRole(args[0])
	if err != nil {
		return errUsage
	}

	cfg, err := config.Load(role)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return err
	}
	logger := logging.New(stdout, cfg.LogLevel).With("version", version, "role", string(role))

	shutdownTelemetry, err := observability.Setup(ctx, observability.Config{
		ServiceVersion: version, Role: string(role), Env: string(cfg.Env),
	})
	if err != nil {
		logger.ErrorContext(ctx, "observability setup failed", "err", err)
		return err
	}
	defer func() {
		if err := shutdownTelemetry(ctx); err != nil {
			logger.WarnContext(ctx, "observability shutdown", "err", err)
		}
	}()

	if role == config.RoleMigrate || role == config.RoleAll {
		status := role == config.RoleMigrate && args[1] == "status"
		if err := runMigrations(ctx, cfg, status, stdout, logger); err != nil {
			return err
		}
		if role == config.RoleMigrate {
			return nil
		}
	}

	// api, worker and all connect as the application user: row level security applies.
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.ErrorContext(ctx, "open database", "err", err)
		return err
	}
	defer pool.Close()

	switch role {
	case config.RoleWorker:
		return work(ctx, cfg, pool, logger)
	case config.RoleAll:
		// API and jobs in one process; if one fails, the other stops too.
		g, gctx := errgroup.WithContext(ctx)
		g.Go(func() error { return work(gctx, cfg, pool, logger) })
		g.Go(func() error { return api(gctx, cfg, pool, logger) })
		return g.Wait()
	default:
		return api(ctx, cfg, pool, logger)
	}
}

func api(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, logger *slog.Logger) error {
	rdb, err := valkey(ctx, cfg, logger)
	if err != nil {
		logger.ErrorContext(ctx, "rate limit setup failed", "err", err)
		return err
	}
	if rdb != nil {
		defer func() { _ = rdb.Close() }()
	}

	// Insert-only (no queues): the api role enqueues jobs, the worker role works them.
	inserter, err := jobs.New(pool, jobs.Config{Logger: logger})
	if err != nil {
		logger.ErrorContext(ctx, "jobs client", "err", err)
		return err
	}

	handler, err := bootstrap.Build(ctx, cfg, pool, bootstrap.Infra{Valkey: rdb, Jobs: inserter}, logger)
	if err != nil {
		logger.ErrorContext(ctx, "bootstrap failed", "err", err)
		return err
	}
	return serve(ctx, cfg, handler, logger)
}

// valkey returns the client of the rate limit counters, or nil when VALKEY_URL is not
// set (only allowed outside production): the rate limits are then disabled. Valkey is
// not checked at startup: it is not a source of truth and the limiters let requests
// through while it is down.
func valkey(ctx context.Context, cfg config.Config, logger *slog.Logger) (*redis.Client, error) {
	if cfg.ValkeyURL == "" {
		logger.WarnContext(ctx, "rate limits disabled: VALKEY_URL is not set")
		return nil, nil
	}
	rdb, err := ratelimit.NewValkeyClient(cfg.ValkeyURL)
	if err != nil {
		return nil, err
	}
	if cfg.RateLimitIPPerMinute == 0 {
		logger.InfoContext(ctx, "general rate limit disabled (RATE_LIMIT_IP_PER_MINUTE=0)")
	} else {
		logger.InfoContext(ctx, "rate limit enabled", "per_minute", cfg.RateLimitIPPerMinute)
	}
	return rdb, nil
}

// work runs the job workers of every module until ctx is cancelled, then stops River:
// running jobs get up to jobs.StopTimeout (10 s) and are then cancelled back to the queue.
func work(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, logger *slog.Logger) error {
	jobsCfg, err := bootstrap.Workers(cfg, pool, logger)
	if err != nil {
		logger.ErrorContext(ctx, "workers", "err", err)
		return err
	}
	client, err := jobs.New(pool, jobsCfg)
	if err != nil {
		logger.ErrorContext(ctx, "jobs client", "err", err)
		return err
	}
	if err := client.Start(ctx); err != nil {
		logger.ErrorContext(ctx, "jobs start failed", "err", err)
		return err
	}
	if client.Working() {
		logger.InfoContext(ctx, "worker started")
	} else {
		logger.InfoContext(ctx, "worker idle: no job workers registered yet")
	}
	<-ctx.Done()
	if err := client.Stop(ctx); err != nil {
		logger.ErrorContext(ctx, "worker stopped with error", "err", err)
		return err
	}
	logger.InfoContext(ctx, "worker stopped")
	return nil
}

// runMigrations connects as the owner of the tables, applies the migrations (or lists
// them) and closes that connection before anything else runs.
func runMigrations(ctx context.Context, cfg config.Config, status bool, stdout io.Writer, logger *slog.Logger) error {
	owner, err := db.Open(ctx, cfg.MigrationDatabaseURL)
	if err != nil {
		logger.ErrorContext(ctx, "open migration database", "err", err)
		return err
	}
	defer owner.Close()

	if status {
		if err := migrate.Status(ctx, owner, stdout); err != nil {
			logger.ErrorContext(ctx, "migrate status failed", "err", err)
			return err
		}
		v, err := jobs.Version(ctx, owner)
		if err != nil {
			logger.ErrorContext(ctx, "river migrate status failed", "err", err)
			return err
		}
		_, err = fmt.Fprintf(stdout, "river\t%d\n", v)
		return err
	}
	// goose first (it creates omni_app and its default privileges), then River.
	if err := migrate.Up(ctx, owner, logger); err != nil {
		logger.ErrorContext(ctx, "migrate failed", "err", err)
		return err
	}
	if err := jobs.Migrate(ctx, owner, logger); err != nil {
		logger.ErrorContext(ctx, "river migrate failed", "err", err)
		return err
	}
	// After the migrations, which create omni_app (spec 0025: no psql needed in production).
	if cfg.AppDBPassword != "" {
		if err := dbuser.Ensure(ctx, owner, cfg.AppDBUser, cfg.AppDBPassword); err != nil {
			logger.ErrorContext(ctx, "application database user failed", "err", err)
			return err
		}
		logger.InfoContext(ctx, "application database user ready", "user", cfg.AppDBUser)
	}
	return nil
}

func serve(ctx context.Context, cfg config.Config, handler http.Handler, logger *slog.Logger) error {
	addr := net.JoinHostPort(cfg.APIHost, strconv.Itoa(cfg.APIPort))
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		logger.ErrorContext(ctx, "listen failed", "err", err)
		return err
	}
	logger.InfoContext(ctx, "api listening", "host", cfg.APIHost, "port", cfg.APIPort, "env", string(cfg.Env))
	if err := httpx.Serve(ctx, httpx.NewServer(addr, handler, logger), ln); err != nil {
		logger.ErrorContext(ctx, "api stopped with error", "err", err)
		return err
	}
	logger.InfoContext(ctx, "api stopped")
	return nil
}
