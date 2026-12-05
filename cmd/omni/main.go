// Command omni is the single backend binary. Subcommands choose the process role (ADR-0019):
//
//	omni migrate up|status   apply or list the database migrations
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/db"
	"github.com/Olmedo1996/omni/internal/platform/logging"
	"github.com/Olmedo1996/omni/internal/platform/migrate"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `usage: omni <command>

commands:
  migrate up       apply pending migrations
  migrate status   list migrations and their state
`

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

var errUsage = errors.New("usage")

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	cfg, err := config.Load()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return err
	}
	logger := logging.New(stdout, cfg.LogLevel).With("version", version, "role", args[0])

	switch args[0] {
	case "migrate":
		if len(args) != 2 || (args[1] != "up" && args[1] != "status") {
			return errUsage
		}
		pool, err := db.Open(ctx, cfg.DatabaseURL)
		if err != nil {
			logger.ErrorContext(ctx, "open database", "err", err)
			return err
		}
		defer pool.Close()
		if args[1] == "status" {
			err = migrate.Status(ctx, pool, stdout)
		} else {
			err = migrate.Up(ctx, pool, logger)
		}
		if err != nil {
			logger.ErrorContext(ctx, "migrate failed", "err", err)
		}
		return err
	default:
		return errUsage
	}
}
