// Package testkit has the shared helpers of the tests that exercise the whole API: the
// environment (API, database, Valkey, Mailpit), a browser with a session and the data it
// needs.
//
// It has no build tag, so that unit tests can read Config; the helpers that start
// containers are only called by integration tests. No binary imports it.
package testkit

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/valkey"

	"github.com/Olmedo1996/omni/internal/bootstrap"
	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/mail/mailtest"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
)

const (
	// Origin is the public URL of the application under test.
	Origin = "http://localhost:5173"
	// Password is the password of every user created by Env.User.
	Password = "correct horse battery"
	// ValkeyImage is the same image as docker-compose.yml.
	ValkeyImage = "valkey/valkey:9-alpine"
)

// Discard is a logger that writes nowhere.
var Discard = slog.New(slog.NewTextHandler(io.Discard, nil))

// SyncBuffer is a log sink safe for concurrent requests.
type SyncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

// Write appends p.
func (b *SyncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// String returns everything written since the last Reset.
func (b *SyncBuffer) String() string { b.mu.Lock(); defer b.mu.Unlock(); return b.buf.String() }

// Reset empties the buffer.
func (b *SyncBuffer) Reset() { b.mu.Lock(); defer b.mu.Unlock(); b.buf.Reset() }

// Env is the whole API (bootstrap.Build) over a migrated database, as the api role.
type Env struct {
	T       *testing.T
	DB      *testdb.DB
	Cfg     config.Config
	Handler http.Handler
	Ident   *identity.Module
	Logs    *SyncBuffer
	Valkey  *redis.Client     // set by WithValkey
	Mailpit *mailtest.Mailpit // set by WithMailpit
}

// Option changes the configuration before the API is built.
type Option func(*config.Config)

// WidgetOrigin is the origin of the web widget under test.
const WidgetOrigin = "https://widget.example.test"

// Config is the configuration of the API under test, with signup enabled.
func Config() config.Config {
	// Built at run time so that secret scanners do not take it for a real key.
	key := strings.Repeat("0123456789abcdef", 2)
	vars := map[string]string{
		"APP_ENV": "test", "DATABASE_URL": "postgres://unused", "APP_PUBLIC_URL": Origin,
		"RATE_LIMIT_KEY": key, "AUTH_SECRET": key,
		"SIGNUP_ENABLED": "true", "MIGRATION_DATABASE_URL": "postgres://unused",
		// The periodic health checks (spec 0023) would change every company's data while
		// a test runs; the tests of the checks run them on purpose.
		"HEALTH_CHECKS_ENABLED": "false",
		// The web widget (spec 0028) is served from its own origin.
		"WIDGET_PUBLIC_URL": WidgetOrigin,
	}
	cfg, err := config.LoadFrom(config.RoleAll, func(k string) string { return vars[k] })
	if err != nil {
		panic("testkit: config: " + err.Error())
	}
	return cfg
}

// New starts a database and builds the API on it. Everything is removed when the test
// ends.
func New(t *testing.T, opts ...Option) *Env {
	t.Helper()
	e := &Env{T: t, DB: testdb.NewMigrated(t), Cfg: Config(), Logs: &SyncBuffer{}}
	t.Cleanup(e.reportErrors)
	for _, o := range opts {
		o(&e.Cfg)
	}
	e.Build()
	return e
}

// maxReportedLogLines bounds the log lines a failed test prints.
const maxReportedLogLines = 30

// reportErrors prints the error and warning lines of Logs when the test failed, so a
// failure that happens only in CI (a 503, a job that never finishes) says why.
func (e *Env) reportErrors() {
	if !e.T.Failed() {
		return
	}
	n := 0
	for line := range strings.Lines(e.Logs.String()) {
		if !strings.Contains(line, `"level":"ERROR"`) && !strings.Contains(line, `"level":"WARN"`) {
			continue
		}
		if n++; n > maxReportedLogLines {
			e.T.Log("testkit: more log lines left out")
			return
		}
		e.T.Log("testkit log: " + strings.TrimSpace(line))
	}
}

// Build builds the API again, e.g. after changing Cfg.
func (e *Env) Build() {
	e.T.Helper()
	inserter, err := jobs.New(e.DB.AppPool, jobs.Config{Logger: Discard})
	require.NoError(e.T, err)
	logger := slog.New(slog.NewJSONHandler(e.Logs, nil))
	// The realtime listener holds a database connection until its context ends.
	ctx, stop := context.WithCancel(context.Background())
	e.T.Cleanup(stop)
	e.Handler, err = bootstrap.Build(ctx, e.Cfg, e.DB.AppPool, bootstrap.Infra{Jobs: inserter, Valkey: e.Valkey}, logger)
	require.NoError(e.T, err)
	e.Ident = identity.New(identity.Deps{Pool: e.DB.AppPool, Logger: Discard, Auth: e.Cfg.Auth})
}

// WithValkey starts a Valkey and rebuilds the API with real rate limits.
func (e *Env) WithValkey() {
	e.T.Helper()
	ctx := context.Background()
	ctr, err := valkey.Run(ctx, ValkeyImage)
	testcontainers.CleanupContainer(e.T, ctr)
	require.NoError(e.T, err)
	url, err := ctr.ConnectionString(ctx)
	require.NoError(e.T, err)
	e.Valkey, err = ratelimit.NewValkeyClient(url)
	require.NoError(e.T, err)
	e.T.Cleanup(func() { _ = e.Valkey.Close() })
	e.Build()
}

// WithMailpit starts a Mailpit and a worker that sends the email jobs to it.
func (e *Env) WithMailpit() *mailtest.Mailpit {
	e.T.Helper()
	ctx := context.Background()
	e.Mailpit = mailtest.StartMailpit(e.T)
	e.Cfg.SMTP = e.Mailpit.SMTP
	jobsCfg, err := bootstrap.Workers(e.Cfg, e.DB.AppPool, Discard)
	require.NoError(e.T, err)
	worker, err := jobs.New(e.DB.AppPool, jobsCfg)
	require.NoError(e.T, err)
	require.NoError(e.T, worker.Start(ctx))
	e.T.Cleanup(func() { _ = worker.Stop(ctx) })
	return e.Mailpit
}

// WithWorker starts a worker of the real jobs (bootstrap.Workers) over the test database,
// so jobs enqueued by the API run. SMTP is not configured: use WithMailpit for email.
func (e *Env) WithWorker() {
	e.T.Helper()
	ctx := context.Background()
	// The worker logs to Logs too, so tests can check what jobs record and that no secret
	// or message content reaches a log.
	jobsCfg, err := bootstrap.Workers(e.Cfg, e.DB.AppPool, slog.New(slog.NewJSONHandler(e.Logs, nil)))
	require.NoError(e.T, err)
	worker, err := jobs.New(e.DB.AppPool, jobsCfg)
	require.NoError(e.T, err)
	require.NoError(e.T, worker.Start(ctx))
	e.T.Cleanup(func() { _ = worker.Stop(ctx) })
}
