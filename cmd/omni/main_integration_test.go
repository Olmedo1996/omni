//go:build integration

package main

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/testdb"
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
