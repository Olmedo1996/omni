//go:build integration

package bootstrap_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/bootstrap"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
)

func countDevUsers(t *testing.T, d *testdb.DB) int {
	t.Helper()
	var n int
	require.NoError(t, d.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM users WHERE email = 'dev@omni.local'`).Scan(&n))
	return n
}

func TestMe_Development(t *testing.T) {
	d := testdb.NewMigrated(t)
	h, err := bootstrap.Build(context.Background(), config.Config{Env: config.Development}, d.Pool, discard)
	require.NoError(t, err)

	rec := get(t, h, "/api/v1/me")
	require.Equal(t, http.StatusOK, rec.Code)
	var me struct {
		ID          string `json:"id"`
		Email       string `json:"email"`
		DisplayName string `json:"display_name"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &me))
	require.Equal(t, "dev@omni.local", me.Email)
	require.Equal(t, "Dev", me.DisplayName)
	require.NotEmpty(t, me.ID)

	// Starting again reuses the same user.
	_, err = bootstrap.Build(context.Background(), config.Config{Env: config.Development}, d.Pool, discard)
	require.NoError(t, err)
	require.Equal(t, 1, countDevUsers(t, d))
}

func TestMe_OutsideDevelopment(t *testing.T) {
	for _, env := range []config.Env{config.Production, config.Test} {
		t.Run(string(env), func(t *testing.T) {
			d := testdb.NewMigrated(t)
			h, err := bootstrap.Build(context.Background(), config.Config{Env: env}, d.Pool, discard)
			require.NoError(t, err)

			rec := get(t, h, "/api/v1/me")
			require.Equal(t, http.StatusUnauthorized, rec.Code)
			require.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
			require.JSONEq(t, `{"type":"about:blank","title":"Unauthorized","status":401}`, rec.Body.String())
			require.Zero(t, countDevUsers(t, d), "no dev user outside development")
		})
	}
}
