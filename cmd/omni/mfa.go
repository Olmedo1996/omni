package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/db"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/logging"
)

const mfaUsage = `usage: omni mfa reset --email <email>

Turns off the two-step sign-in of an account that lost its app and its backup codes, closes
all its sessions and emails the person (spec 0036). They set it up again when they sign in.
`

// parseMFAReset reads the flags of omni mfa reset.
func parseMFAReset(args []string, stderr io.Writer) (string, error) {
	if len(args) == 0 || args[0] != "reset" {
		_, _ = fmt.Fprint(stderr, mfaUsage)
		return "", errUsage
	}
	var email string
	fs := flag.NewFlagSet("omni mfa reset", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { _, _ = fmt.Fprint(stderr, mfaUsage) }
	fs.StringVar(&email, "email", "", "email of the account")
	if err := fs.Parse(args[1:]); err != nil {
		return "", errUsage
	}
	if fs.NArg() > 0 || email == "" {
		fs.Usage()
		return "", errUsage
	}
	return email, nil
}

// mfaReset runs omni mfa reset with the cli role: only DATABASE_URL. The notice email goes
// through the job queue, so a worker sends it.
func mfaReset(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	email, err := parseMFAReset(args, stderr)
	if err != nil {
		return err
	}
	cfg, err := config.Load(config.RoleCLI)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return err
	}
	logger := logging.New(stderr, cfg.LogLevel).With("version", version, "role", string(config.RoleCLI))
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "open database:", err)
		return err
	}
	defer pool.Close()
	inserter, err := jobs.New(pool, jobs.Config{Logger: logger})
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "jobs:", err)
		return err
	}

	ident := identity.New(identity.Deps{Pool: pool, Logger: logger, Auth: cfg.Auth, Jobs: inserter})
	had, err := ident.ResetMFAByEmail(ctx, email)
	if errors.Is(err, identity.ErrUserNotFound) {
		// Not the email itself: stderr is the log stream in containers.
		_, _ = fmt.Fprintln(stderr, "no account with that --email")
		return err
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "reset two-step sign-in:", err)
		return err
	}
	if !had {
		_, err = fmt.Fprintln(stdout, "two-step sign-in was already off for that account")
		return err
	}
	_, err = fmt.Fprintln(stdout, "two-step sign-in reset: the sessions were closed and the person was emailed")
	return err
}
