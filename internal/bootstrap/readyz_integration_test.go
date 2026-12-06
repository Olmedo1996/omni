//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/bootstrap"
	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/db"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
)

func timedGet(t *testing.T, h http.Handler, path string, want int) {
	t.Helper()
	start := time.Now()
	rec := get(t, h, path)
	require.Equal(t, want, rec.Code, path)
	require.Less(t, time.Since(start), 3*time.Second, path)
}

// Database stopped while the API runs (connections refused).
func TestDatabaseDown_ProbesAndMe(t *testing.T) {
	ctx := context.Background()
	d := testdb.NewMigrated(t)
	h, err := bootstrap.Build(ctx, loadConfig(t, config.Development), d.AppPool, bootstrap.Infra{}, discard)
	require.NoError(t, err)
	_, cookies := login(t, h, "omni-dev-password")

	timedGet(t, h, "/readyz", http.StatusOK)
	require.Equal(t, http.StatusOK, getWith(t, h, "/api/v1/me", cookies).Code)

	stop := 0 * time.Second
	require.NoError(t, d.Container.Stop(ctx, &stop))

	timedGet(t, h, "/readyz", http.StatusServiceUnavailable)
	start := time.Now()
	rec := getWith(t, h, "/api/v1/me", cookies)
	require.Equal(t, http.StatusServiceUnavailable, rec.Code, "an outage is not a logout")
	require.Empty(t, rec.Result().Cookies(), "the cookies are kept")
	require.Less(t, time.Since(start), 3*time.Second)
	timedGet(t, h, "/healthz", http.StatusOK) // liveness does not depend on the database
}

// Database unreachable without a refusal (packets dropped): the 2 s query and ping
// timeouts, not the OS TCP timeout, bound the answer.
func TestDatabaseUnreachable_AnswersWithinTimeout(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, "postgres://omni:omni@10.255.255.1:5432/omni?sslmode=disable")
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	ident := identity.New(identity.Deps{Pool: pool, Logger: discard, Auth: loadConfig(t, config.Development).Auth})
	ping := func(ctx context.Context) error { return db.Ping(ctx, pool) }
	h := bootstrap.NewRouter(discard, ping, bootstrap.API{Authn: ident.Authenticator()}, ident.Mount)

	timedGet(t, h, "/readyz", http.StatusServiceUnavailable)
	start := time.Now()
	rec := getWith(t, h, "/api/v1/me", []*http.Cookie{{Name: "omni_session", Value: "token"}})
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	require.Less(t, time.Since(start), 3*time.Second)
}
