//go:build integration

package main

import (
	"bytes"
	"context"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = ln.Close() }()
	return ln.Addr().(*net.TCPAddr).Port
}

// runUntilStopped starts `omni <args>`, lets it run, cancels it (what SIGTERM does) and
// returns how long it took to stop.
func runUntilStopped(t *testing.T, args []string, ready func() bool) time.Duration {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- run(ctx, args, &out, &out) }()

	require.Eventually(t, ready, 20*time.Second, 100*time.Millisecond, "process ready: %s", &out)
	start := time.Now()
	cancel()
	select {
	case err := <-done:
		require.NoError(t, err, out.String())
	case <-time.After(15 * time.Second):
		t.Fatalf("did not stop: %s", out.String())
	}
	return time.Since(start)
}

func setEnv(t *testing.T, d *testdb.DB) {
	t.Helper()
	t.Setenv("APP_ENV", "test")
	t.Setenv("DATABASE_URL", d.AppURL)
	t.Setenv("MIGRATION_DATABASE_URL", d.URL)
	t.Setenv("VALKEY_URL", "")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("LOG_LEVEL", "error")
}

// Acceptance criterion 6: `omni worker` stops within 10 s of SIGTERM.
func TestWorker_StopsOnSignal(t *testing.T) {
	d := testdb.NewMigrated(t)
	setEnv(t, d)
	started := time.Now()
	took := runUntilStopped(t, []string{"worker"}, func() bool { return time.Since(started) > time.Second })
	require.Less(t, took, 10*time.Second)
}

// `omni all` migrates, serves the API and works jobs in one process, and stops cleanly.
func TestAll_ServesAndStops(t *testing.T) {
	d := testdb.NewMigrated(t)
	setEnv(t, d)
	port := freePort(t)
	t.Setenv("API_HOST", "127.0.0.1")
	t.Setenv("API_PORT", strconv.Itoa(port))

	took := runUntilStopped(t, []string{"all"}, func() bool {
		resp, err := http.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/readyz") //nolint:noctx // test
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	})
	require.Less(t, took, 10*time.Second)
}

// Spec 0004: omni tenant create makes an existing user admin of a new company, as the
// application user (cli role), and closes /setup; an unknown email creates nothing.
func TestTenantCreate_ExistingAdmin(t *testing.T) {
	d := testdb.NewMigrated(t)
	setEnv(t, d)
	ctx := context.Background()
	ident := identity.New(identity.Deps{Pool: d.AppPool, Logger: slog.New(slog.DiscardHandler)})
	p, err := ident.PreparePassword(ctx, "ana@example.com", "correct horse battery")
	require.NoError(t, err)
	require.NoError(t, tx.NewRunner(d.AppPool, slog.New(slog.DiscardHandler)).WithoutTenant(ctx, "test.user", func(ctx context.Context) error {
		_, err := ident.CreateUserTx(ctx, identity.NewUser{Email: "ana@example.com", DisplayName: "Ana"}, p)
		return err
	}))
	count := func(sql string) (n int) {
		require.NoError(t, d.Pool.QueryRow(ctx, sql).Scan(&n))
		return n
	}

	var stdout, stderr bytes.Buffer
	err = run(ctx, []string{"tenant", "create", "--name", "Nobody Inc", "--admin-email", "zoe@example.com"}, &stdout, &stderr)
	require.Error(t, err)
	require.Contains(t, stderr.String(), "no user with that --admin-email")
	require.NotContains(t, stderr.String(), "zoe@example.com")
	require.Zero(t, count(`SELECT count(*) FROM tenants`))

	stdout.Reset()
	err = run(ctx, []string{"tenant", "create", "--name", "Acme", "--admin-email", "ANA@example.com", "--locale", "en"}, &stdout, &stderr)
	require.NoError(t, err, stderr.String())
	require.Contains(t, stdout.String(), `company "Acme" created`)
	require.Equal(t, 1, count(`SELECT count(*) FROM tenants t JOIN memberships m ON m.tenant_id = t.id
		JOIN users u ON u.id = m.user_id WHERE t.name = 'Acme' AND t.default_locale = 'en' AND m.role = 'admin' AND u.email = 'ana@example.com'`))
	require.Equal(t, 1, count(`SELECT count(*) FROM installation WHERE setup_completed_at IS NOT NULL`))
}
