package app_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/app"
	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

func TestAuthorize(t *testing.T) {
	_, err := app.Authorize(context.Background(), domain.PermTenantRead)
	require.ErrorIs(t, err, domain.ErrNoActiveTenant)

	tid := uuid.New()
	ctx := app.WithMember(context.Background(), app.Member{TenantID: tid, UserID: uuid.New(), Role: domain.RoleAgent})
	got, ok := ptenancy.TenantID(ctx)
	require.True(t, ok)
	require.Equal(t, tid, got)

	m, err := app.Authorize(ctx, domain.PermMembersRead)
	require.NoError(t, err)
	require.Equal(t, domain.RoleAgent, m.Role)
	_, err = app.Authorize(ctx, domain.PermMembersManage)
	require.ErrorIs(t, err, domain.ErrForbidden)
}

func TestAuthorize_ExpectedTenant(t *testing.T) {
	tid := uuid.New()
	ctx := app.WithMember(context.Background(), app.Member{TenantID: tid, UserID: uuid.New(), Role: domain.RoleAdmin})

	_, err := app.Authorize(app.WithExpectedTenant(ctx, tid), domain.PermTenantRead)
	require.NoError(t, err, "the tab expects the session's company")

	_, err = app.Authorize(app.WithExpectedTenant(ctx, uuid.New()), domain.PermTenantRead)
	require.ErrorIs(t, err, domain.ErrActiveTenantChanged, "another tab switched the company")

	_, err = app.Authorize(app.WithExpectedTenant(context.Background(), tid), domain.PermTenantRead)
	require.ErrorIs(t, err, domain.ErrNoActiveTenant, "without a company the old answer stays")
}
