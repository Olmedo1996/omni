//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/valkey"

	"github.com/Olmedo1996/omni/internal/bootstrap"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
)

// Spec 0003 §11 "Enumeración": sign-up, resend and forgot answer the same status and
// body for an existing and an unknown email.
func TestEnumeration_SameAnswers(t *testing.T) {
	d := testdb.NewMigrated(t)
	inserter, err := jobs.New(d.AppPool, jobs.Config{Logger: discard})
	require.NoError(t, err)
	cfg := loadConfig(t, config.Development)
	cfg.Auth.SignupEnabled = true
	h, err := bootstrap.Build(context.Background(), cfg, d.AppPool, bootstrap.Infra{Jobs: inserter}, discard)
	require.NoError(t, err)

	for _, tc := range []struct{ path, existing, unknown string }{
		{"/api/v1/auth/signup", `{"email":"dev@omni.local","display_name":"X","password":"correct horse battery"}`, `{"email":"nobody@example.com","display_name":"X","password":"correct horse battery"}`},
		{"/api/v1/auth/email-verification/resend", `{"email":"dev@omni.local"}`, `{"email":"nobody@example.com"}`},
		{"/api/v1/auth/password/forgot", `{"email":"dev@omni.local"}`, `{"email":"nobody@example.com"}`},
	} {
		a, b := post(t, h, tc.path, tc.existing), post(t, h, tc.path, tc.unknown)
		require.Equal(t, http.StatusAccepted, a.Code, tc.path)
		require.Equal(t, a.Code, b.Code, tc.path)
		require.Equal(t, a.Body.String(), b.Body.String(), tc.path)
	}

	wrong := post(t, h, "/api/v1/auth/login", `{"email":"dev@omni.local","password":"wrong horse battery"}`)
	unknown := post(t, h, "/api/v1/auth/login", `{"email":"nobody@example.com","password":"wrong horse battery"}`)
	require.Equal(t, http.StatusUnauthorized, wrong.Code)
	require.Equal(t, problem(t, wrong)["code"], problem(t, unknown)["code"])
	require.Equal(t, problem(t, wrong)["detail"], problem(t, unknown)["detail"])
}

// Spec 0003 §5: login per email → 429 rate_limited with Retry-After, counted in Valkey.
func TestLoginRateLimit_PerEmail(t *testing.T) {
	ctx := context.Background()
	d := testdb.NewMigrated(t)
	ctr, err := valkey.Run(ctx, "valkey/valkey:9-alpine")
	testcontainers.CleanupContainer(t, ctr)
	require.NoError(t, err)
	url, err := ctr.ConnectionString(ctx)
	require.NoError(t, err)
	rdb, err := ratelimit.NewValkeyClient(url)
	require.NoError(t, err)
	t.Cleanup(func() { _ = rdb.Close() })

	h, err := bootstrap.Build(ctx, loadConfig(t, config.Development), d.AppPool, bootstrap.Infra{Valkey: rdb}, discard)
	require.NoError(t, err)
	for i := range 10 {
		rec := post(t, h, "/api/v1/auth/login", `{"email":"dev@omni.local","password":"wrong horse battery"}`)
		require.Equal(t, http.StatusUnauthorized, rec.Code, "attempt %d", i+1)
	}
	rec := post(t, h, "/api/v1/auth/login", `{"email":"dev@omni.local","password":"omni-dev-password"}`)
	require.Equal(t, http.StatusTooManyRequests, rec.Code, "the 11th attempt in 15 minutes, even with the right password")
	require.Equal(t, "rate_limited", problem(t, rec)["code"])
	require.NotEmpty(t, rec.Header().Get("Retry-After"))

	keys, err := rdb.Keys(ctx, "*rl:login_email:*").Result()
	require.NoError(t, err)
	require.Len(t, keys, 1)
	require.NotContains(t, keys[0], "dev@omni.local")
}
