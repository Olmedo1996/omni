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

// lockSpy records which company was locked.
type lockSpy struct {
	app.Tenants // nil: anything not overridden panics
	locked      []uuid.UUID
}

func (l *lockSpy) Lock(_ context.Context, id uuid.UUID) error {
	l.locked = append(l.locked, id)
	return nil
}

// roster is a memberships repository with a fixed list.
type roster struct {
	app.Memberships
	byTenant map[uuid.UUID][]app.Membership
}

func (r roster) List(_ context.Context, tenantID uuid.UUID) ([]app.Membership, error) {
	return r.byTenant[tenantID], nil
}

func TestLockTenantTx_LocksTheCompanyOfTheContext(t *testing.T) {
	spy := &lockSpy{}
	svc, _ := newService(func(d *app.Deps) { d.Tenants = spy })
	tid := uuid.New()

	require.NoError(t, svc.LockTenantTx(ptenancy.WithTenantID(context.Background(), tid)))
	require.Equal(t, []uuid.UUID{tid}, spy.locked)

	// Without a company in the context there is nothing to lock: never lock "some" company.
	require.ErrorIs(t, svc.LockTenantTx(context.Background()), domain.ErrNoActiveTenant)
	require.Len(t, spy.locked, 1)
}

func TestRolesByUsersTx_OnlyMembersOfTheCompanyOfTheContext(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	admin, agent, outsider, other := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	svc, _ := newService(func(d *app.Deps) {
		d.Memberships = roster{byTenant: map[uuid.UUID][]app.Membership{
			a: {{TenantID: a, UserID: admin, Role: domain.RoleAdmin}, {TenantID: a, UserID: agent, Role: domain.RoleAgent}},
			b: {{TenantID: b, UserID: other, Role: domain.RoleSupervisor}},
		}}
	})
	ctx := ptenancy.WithTenantID(context.Background(), a)

	got, err := svc.RolesByUsersTx(ctx, []uuid.UUID{admin, agent, outsider, other})
	require.NoError(t, err)
	require.Equal(t, map[uuid.UUID]domain.Role{admin: domain.RoleAdmin, agent: domain.RoleAgent}, got,
		"people of another company or of none are not in the answer")

	got, err = svc.RolesByUsersTx(ctx, nil)
	require.NoError(t, err)
	require.Empty(t, got)

	_, err = svc.RolesByUsersTx(context.Background(), []uuid.UUID{admin})
	require.ErrorIs(t, err, domain.ErrNoActiveTenant)
}
