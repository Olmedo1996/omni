// Command omni is the single backend binary. Subcommands choose the process role (ADR-0019):
//
//	omni api                 serve the HTTP API (never migrates)
//	omni migrate up|status   apply or list the database migrations (goose, then River)
//	omni all                 migrate up, then serve the API (development and small installs)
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

	"github.com/Olmedo1996/omni/internal/bootstrap"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/db"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/logging"
	"github.com/Olmedo1996/omni/internal/platform/migrate"
	"github.com/Olmedo1996/omni/internal/platform/observability"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `usage: omni <command>

commands:
  api              serve the HTTP API (never migrates)
  migrate up       apply pending migrations
  migrate status   list migrations and their state
  all              migrate up, then serve the API
`

var errUsage = errors.New("usage")

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	if err != nil {
		if errors.Is(err, errUsage) {
			_, _ = fmt.Fprint(os.Stderr, usage)
			os.Exit(2)
		}
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	switch {
	case (args[0] == "api" || args[0] == "all") && len(args) == 1:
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

	// The API connects as the application user: row level security applies to it.
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.ErrorContext(ctx, "open database", "err", err)
		return err
	}
	defer pool.Close()

	handler, err := bootstrap.Build(ctx, cfg, pool, logger)
	if err != nil {
		logger.ErrorContext(ctx, "bootstrap failed", "err", err)
		return err
	}
	return serve(ctx, cfg, handler, logger)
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
