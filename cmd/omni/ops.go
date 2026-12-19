package main

// Operator commands of a self-hosted install (spec 0025): check the configuration,
// generate secrets and probe the API from inside its container (the distroless image has
// no shell and no curl).

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/db"
	"github.com/Olmedo1996/omni/internal/platform/mail"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
	"github.com/Olmedo1996/omni/internal/platform/storage"
)

const configUsage = `usage: omni config check [--connect]   validate the configuration of api, worker and migrate
       omni config secrets           print new random secrets for a .env (KEY=value lines)
`

// checkTimeout bounds each connection test of config check --connect.
const checkTimeout = 10 * time.Second

func configCmd(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, configUsage)
		return errUsage
	}
	switch args[0] {
	case "secrets":
		if len(args) != 1 {
			_, _ = fmt.Fprint(stderr, configUsage)
			return errUsage
		}
		return printSecrets(stdout)
	case "check":
		fs := flag.NewFlagSet("omni config check", flag.ContinueOnError)
		fs.SetOutput(stderr)
		fs.Usage = func() { _, _ = fmt.Fprint(stderr, configUsage) }
		connect := fs.Bool("connect", false, "also connect to PostgreSQL, Valkey and SMTP")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() > 0 {
			return errUsage
		}
		return configCheck(ctx, getenv, *connect, stdout)
	default:
		_, _ = fmt.Fprint(stderr, configUsage)
		return errUsage
	}
}

// errCheckFailed makes config check exit with 1 after printing every problem.
var errCheckFailed = errors.New("config check failed")

// configCheck prints one line per role and per connection, never a value. Configuration
// errors already name the variable without quoting secrets (config package).
func configCheck(ctx context.Context, getenv func(string) string, connect bool, out io.Writer) error {
	ok := true
	line := func(name string, err error) {
		if err != nil {
			ok = false
			_, _ = fmt.Fprintf(out, "FAIL  %-28s %s\n", name, strings.TrimPrefix(err.Error(), "config: "))
			return
		}
		_, _ = fmt.Fprintf(out, "ok    %s\n", name)
	}

	if v := getenv("OMNI_VERSION"); v != "" {
		var err error
		if v == "latest" {
			err = errors.New("OMNI_VERSION=latest is not allowed: pin a version such as v0.1.0 so updates happen only when you choose")
		}
		line("OMNI_VERSION", err)
	}
	if env := getenv("APP_ENV"); env != "" && env != string(config.Production) {
		_, _ = fmt.Fprintf(out, "note  APP_ENV is %q, not production: development conveniences and relaxed checks apply\n", env)
	}

	cfgs := map[config.Role]config.Config{}
	for _, role := range []config.Role{config.RoleAPI, config.RoleWorker, config.RoleMigrate} {
		cfg, err := config.LoadFrom(role, getenv)
		line("config "+string(role), err)
		if err == nil {
			cfgs[role] = cfg
		}
	}

	if cfg, has := cfgs[config.RoleAPI]; has && cfg.Widget.Origin() == "" {
		_, _ = fmt.Fprintln(out, "note  WIDGET_PUBLIC_URL is not set: the web widget cannot be installed (spec 0028)")
	}
	if cfg, has := cfgs[config.RoleAPI]; has && !cfg.Storage.Configured() {
		_, _ = fmt.Fprintln(out, "note  S3_BUCKET is not set: attachments are off (spec 0029)")
	}

	if connect {
		if cfg, has := cfgs[config.RoleAPI]; has {
			line("database (application user)", pingDB(ctx, cfg.DatabaseURL))
			if cfg.ValkeyURL != "" {
				line("valkey", pingValkey(ctx, cfg.ValkeyURL))
			}
			line("smtp", checkSMTP(ctx, cfg.SMTP))
			if cfg.Storage.Configured() {
				line("s3 bucket", pingStorage(ctx, cfg.Storage))
			}
		}
		if cfg, has := cfgs[config.RoleMigrate]; has {
			line("database (owner of the tables)", pingDB(ctx, cfg.MigrationDatabaseURL))
		}
	}

	if !ok {
		return errCheckFailed
	}
	_, _ = fmt.Fprintln(out, "config check: ok")
	return nil
}

func pingDB(ctx context.Context, url string) error {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	pool, err := db.Open(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	return db.Ping(ctx, pool)
}

func pingStorage(ctx context.Context, cfg config.Storage) error {
	store, err := storage.New(storage.FromConfig(cfg))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	return store.Ping(ctx)
}

func pingValkey(ctx context.Context, url string) error {
	rdb, err := ratelimit.NewValkeyClient(url)
	if err != nil {
		return err
	}
	defer func() { _ = rdb.Close() }()
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	return rdb.Ping(ctx).Err()
}

func checkSMTP(ctx context.Context, cfg config.SMTP) error {
	s, err := mail.NewSMTPSender(cfg)
	if err != nil {
		return err
	}
	return s.Check(ctx)
}

// printSecrets writes new random values for every secret of the production .env. Hex
// keeps the database and Valkey passwords safe inside URLs.
func printSecrets(out io.Writer) error {
	hexOf := func(n int) (string, error) {
		b := make([]byte, n)
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		return hex.EncodeToString(b), nil
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return err
	}
	lines := []string{"SECRETS_ENCRYPTION_KEYS=1:" + base64.StdEncoding.EncodeToString(key)}
	for _, name := range []string{"AUTH_SECRET", "RATE_LIMIT_KEY", "POSTGRES_PASSWORD", "APP_DB_PASSWORD", "VALKEY_PASSWORD", "S3_SECRET_KEY"} {
		v, err := hexOf(32)
		if err != nil {
			return err
		}
		lines = append(lines, name+"="+v)
	}
	// Browser pushes (spec 0030): a VAPID key pair, the two lines together.
	pub, priv, err := config.GenerateVAPID()
	if err != nil {
		return err
	}
	lines = append(lines, "VAPID_PUBLIC_KEY="+pub, "VAPID_PRIVATE_KEY="+priv)
	_, err = fmt.Fprintln(out, strings.Join(lines, "\n"))
	return err
}

const healthcheckUsage = `usage: omni healthcheck [--url http://127.0.0.1:8080/readyz]
`

// healthcheck exits 0 when the API answers 200 on its readiness probe. Docker runs it as
// the container healthcheck.
func healthcheck(ctx context.Context, args []string, getenv func(string) string, stderr io.Writer) error {
	port := getenv("API_PORT")
	if port == "" {
		port = "8080"
	}
	fs := flag.NewFlagSet("omni healthcheck", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { _, _ = fmt.Fprint(stderr, healthcheckUsage) }
	url := fs.String("url", "http://127.0.0.1:"+port+"/readyz", "URL that must answer 200")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return errUsage
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, *url, nil)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "healthcheck:", err)
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "healthcheck:", err)
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		err := fmt.Errorf("healthcheck: %s answered %d", *url, resp.StatusCode)
		_, _ = fmt.Fprintln(stderr, err)
		return err
	}
	return nil
}
