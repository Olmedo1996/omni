package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/db"
	"github.com/Olmedo1996/omni/internal/platform/logging"
)

const tenantUsage = `usage: omni tenant create --name <name> --admin-email <email> [--locale es|en] [--time-zone <IANA>]

Creates a company whose admin is an existing user, and marks the installation configured.
`

// parseTenantCreate reads the flags of omni tenant create.
func parseTenantCreate(args []string, stderr io.Writer) (tenancy.CLITenant, error) {
	if len(args) == 0 || args[0] != "create" {
		_, _ = fmt.Fprint(stderr, tenantUsage)
		return tenancy.CLITenant{}, errUsage
	}
	var in tenancy.CLITenant
	fs := flag.NewFlagSet("omni tenant create", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { _, _ = fmt.Fprint(stderr, tenantUsage) }
	fs.StringVar(&in.Name, "name", "", "company name")
	fs.StringVar(&in.AdminEmail, "admin-email", "", "email of an existing user, the first admin")
	fs.Func("locale", "default language: es or en (default es)", func(v string) error { in.Locale = &v; return nil })
	fs.Func("time-zone", "IANA time zone (default UTC)", func(v string) error { in.TimeZone = &v; return nil })
	if err := fs.Parse(args[1:]); err != nil {
		return tenancy.CLITenant{}, errUsage
	}
	if fs.NArg() > 0 || in.Name == "" || in.AdminEmail == "" {
		fs.Usage()
		return tenancy.CLITenant{}, errUsage
	}
	return in, nil
}

// tenantCreate runs omni tenant create with the cli role: only DATABASE_URL (the
// application user, so row level security applies as in the API).
func tenantCreate(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	in, err := parseTenantCreate(args, stderr)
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

	ident := identity.New(identity.Deps{Pool: pool, Logger: logger, Auth: cfg.Auth})
	ten := tenancy.New(tenancy.Deps{Pool: pool, Logger: logger, Auth: cfg.Auth, Identity: ident})
	id, err := ten.CreateTenantCLI(ctx, in)
	if errors.Is(err, tenancy.ErrAdminNotFound) {
		// Not the email itself: stderr is the log stream in containers.
		_, _ = fmt.Fprintln(stderr, "no user with that --admin-email: create the account first (or create the company with another admin and invite them)")
		return err
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "create company:", err)
		return err
	}
	_, err = fmt.Fprintf(stdout, "company %q created: %s\n", in.Name, id)
	return err
}
