package tenancy_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/tenancy"
)

func TestTenantID(t *testing.T) {
	_, ok := tenancy.TenantID(context.Background())
	require.False(t, ok, "no tenant by default")

	a := uuid.MustParse("0190c8a2-0000-7000-8000-00000000000a")
	got, ok := tenancy.TenantID(tenancy.WithTenantID(context.Background(), a))
	require.True(t, ok)
	require.Equal(t, a, got)

	_, ok = tenancy.TenantID(tenancy.WithTenantID(context.Background(), uuid.Nil))
	require.False(t, ok, "uuid.Nil is not a tenant")
}
