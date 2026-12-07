//go:build integration

package tenancy_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/valkey"

	"github.com/Olmedo1996/omni/internal/bootstrap"
	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/mail/mailtest"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

const (
	origin   = "http://localhost:5173"
	password = "correct horse battery"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

// syncBuffer is a log sink safe for concurrent requests.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}
func (b *syncBuffer) String() string { b.mu.Lock(); defer b.mu.Unlock(); return b.buf.String() }
func (b *syncBuffer) Reset()         { b.mu.Lock(); defer b.mu.Unlock(); b.buf.Reset() }

// env is the whole API (bootstrap.Build) over a migrated database, as the api role.
type env struct {
	t      *testing.T
	valkey *redis.Client
	d      *testdb.DB
	cfg    config.Config
	h      http.Handler
	ident  *identity.Module
	logs   *syncBuffer
	mp     *mailtest.Mailpit
}

type option func(*config.Config)

func testConfig(t *testing.T) config.Config {
	t.Helper()
	vars := map[string]string{
		"APP_ENV": "test", "DATABASE_URL": "postgres://unused", "APP_PUBLIC_URL": origin,
		"RATE_LIMIT_KEY": "0123456789abcdef0123456789abcdef", "AUTH_SECRET": "0123456789abcdef0123456789abcdef",
		"SIGNUP_ENABLED": "true", "MIGRATION_DATABASE_URL": "postgres://unused",
	}
	cfg, err := config.LoadFrom(config.RoleAll, func(k string) string { return vars[k] })
	require.NoError(t, err)
	return cfg
}

func newEnv(t *testing.T, opts ...option) *env {
	t.Helper()
	e := &env{t: t, d: testdb.NewMigrated(t), cfg: testConfig(t), logs: &syncBuffer{}}
	for _, o := range opts {
		o(&e.cfg)
	}
	e.build()
	return e
}

func (e *env) build() {
	e.t.Helper()
	inserter, err := jobs.New(e.d.AppPool, jobs.Config{Logger: discard})
	require.NoError(e.t, err)
	logger := slog.New(slog.NewJSONHandler(e.logs, nil))
	e.h, err = bootstrap.Build(context.Background(), e.cfg, e.d.AppPool, bootstrap.Infra{Jobs: inserter, Valkey: e.valkey}, logger)
	require.NoError(e.t, err)
	e.ident = identity.New(identity.Deps{Pool: e.d.AppPool, Logger: discard, Auth: e.cfg.Auth})
}

// withValkey rebuilds the API with real rate limits.
func (e *env) withValkey() {
	e.t.Helper()
	ctx := context.Background()
	ctr, err := valkey.Run(ctx, "valkey/valkey:9-alpine")
	testcontainers.CleanupContainer(e.t, ctr)
	require.NoError(e.t, err)
	url, err := ctr.ConnectionString(ctx)
	require.NoError(e.t, err)
	e.valkey, err = ratelimit.NewValkeyClient(url)
	require.NoError(e.t, err)
	e.t.Cleanup(func() { _ = e.valkey.Close() })
	e.build()
}

// withMailpit sends the email jobs to a Mailpit through a worker.
func (e *env) withMailpit() *mailtest.Mailpit {
	e.t.Helper()
	ctx := context.Background()
	e.mp = mailtest.StartMailpit(e.t)
	e.cfg.SMTP = e.mp.SMTP
	jobsCfg, err := bootstrap.Workers(e.cfg, e.d.AppPool, discard)
	require.NoError(e.t, err)
	worker, err := jobs.New(e.d.AppPool, jobsCfg)
	require.NoError(e.t, err)
	require.NoError(e.t, worker.Start(ctx))
	e.t.Cleanup(func() { _ = worker.Stop(ctx) })
	return e.mp
}

// user creates a confirmed user with password through identity's API.
func (e *env) user(email string) uuid.UUID {
	e.t.Helper()
	ctx := context.Background()
	p, err := e.ident.PreparePassword(ctx, email, password)
	require.NoError(e.t, err)
	var uid uuid.UUID
	require.NoError(e.t, tx.NewRunner(e.d.AppPool, discard).WithoutTenant(ctx, "test.user", func(ctx context.Context) error {
		uid, err = e.ident.CreateUserTx(ctx, identity.NewUser{Email: email, DisplayName: strings.Split(email, "@")[0]}, p)
		return err
	}))
	return uid
}

// company creates a company with members directly in the database (as the owner).
func (e *env) company(name string, members map[uuid.UUID]string) uuid.UUID {
	e.t.Helper()
	tid := id.New()
	e.exec(`INSERT INTO tenants (id, name) VALUES ($1, $2)`, tid, name)
	for u, role := range members {
		e.exec(`INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, $3)`, tid, u, role)
	}
	return tid
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	_, err := e.d.Pool.Exec(context.Background(), sql, args...)
	require.NoError(e.t, err)
}

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	require.NoError(e.t, e.d.Pool.QueryRow(context.Background(), sql, args...).Scan(&n))
	return n
}

// client is a browser with the cookies of one login.
type client struct {
	e       *env
	cookies []*http.Cookie
	csrf    string
	userID  uuid.UUID
	// expect is the company the tab believes is active (X-Omni-Tenant), if set.
	expect uuid.UUID
}

// anon is a browser without session.
func (e *env) anon() *client { return &client{e: e} }

func (e *env) login(email string) *client {
	e.t.Helper()
	c := e.anon()
	rec := c.do(http.MethodPost, "/api/v1/auth/login", `{"email":"`+email+`","password":"`+password+`"}`)
	require.Equal(e.t, http.StatusOK, rec.Code, rec.Body.String())
	c.cookies = rec.Result().Cookies()
	for _, k := range c.cookies {
		if k.Name == "omni_csrf" {
			c.csrf = k.Value
		}
	}
	var me struct {
		ID uuid.UUID `json:"id"`
	}
	require.NoError(e.t, json.Unmarshal(c.do(http.MethodGet, "/api/v1/me", "").Body.Bytes(), &me))
	c.userID = me.ID
	return c
}

func (c *client) do(method, path, body string) *httptest.ResponseRecorder {
	c.e.t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Origin", origin)
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	if c.expect != uuid.Nil {
		req.Header.Set("X-Omni-Tenant", c.expect.String())
	}
	for _, k := range c.cookies {
		req.AddCookie(k)
	}
	rec := httptest.NewRecorder()
	c.e.h.ServeHTTP(rec, req)
	return rec
}

// json decodes the body of rec into a map, after checking the status.
func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, status int) T {
	t.Helper()
	require.Equal(t, status, rec.Code, rec.Body.String())
	var v T
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &v))
	return v
}

func code(t *testing.T, rec *httptest.ResponseRecorder, status int) string {
	t.Helper()
	p := decode[map[string]any](t, rec, status)
	c, _ := p["code"].(string)
	return c
}

// activate sets the active company of the client's session directly in the database.
func (c *client) activate(tenantID uuid.UUID) {
	c.e.exec(`UPDATE sessions SET active_tenant_id = $1 WHERE user_id = $2`, tenantID, c.userID)
}
