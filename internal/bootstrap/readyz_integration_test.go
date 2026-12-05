//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/bootstrap"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
)

func TestReadyz_FollowsTheDatabase(t *testing.T) {
	ctx := context.Background()
	d := testdb.New(t)
	h, err := bootstrap.Build(ctx, config.Config{Env: config.Production}, d.Pool, discard)
	require.NoError(t, err)

	require.Equal(t, http.StatusOK, get(t, h, "/readyz").Code)

	stop := 0 * time.Second
	require.NoError(t, d.Container.Stop(ctx, &stop))

	start := time.Now()
	rec := get(t, h, "/readyz")
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	require.Less(t, time.Since(start), 3*time.Second)

	require.Equal(t, http.StatusOK, get(t, h, "/healthz").Code, "liveness does not depend on the database")
}
