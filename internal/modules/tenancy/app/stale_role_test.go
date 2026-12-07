package app_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/app"
	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
)

// demotedMemberships says the actor is an agent now: the middleware read "admin" in an earlier
// transaction. Only Get is implemented; any other call panics (the embedded nil interface).
type demotedMemberships struct{ app.Memberships }

func (demotedMemberships) Get(_ context.Context, tid, uid uuid.UUID) (app.Membership, error) {
	return app.Membership{TenantID: tid, UserID: uid, Role: domain.RoleAgent}, nil
}

type lockOnly struct{ app.Tenants }

func (lockOnly) Lock(context.Context, uuid.UUID) error { return nil }

// An admin demoted while the request was in flight does not act as admin: every admin write
// reads the role again inside its transaction (members after locking the company).
func TestAdminWrites_RereadTheRole(t *testing.T) {
	svc, _ := newService(func(d *app.Deps) {
		d.Memberships = demotedMemberships{}
		d.Tenants = lockOnly{}
	})
	ctx := app.WithMember(context.Background(), app.Member{TenantID: uuid.New(), UserID: uuid.New(), Role: domain.RoleAdmin})
	target := uuid.New()

	_, err := svc.ChangeRole(ctx, target, domain.RoleAgent)
	require.ErrorIs(t, err, domain.ErrForbidden)
	require.ErrorIs(t, svc.RemoveMember(ctx, target), domain.ErrForbidden)
	_, err = svc.Invite(ctx, "zoe@example.com", domain.RoleAdmin)
	require.ErrorIs(t, err, domain.ErrForbidden)
	require.ErrorIs(t, svc.ResendInvitation(ctx, uuid.New()), domain.ErrForbidden)
	require.ErrorIs(t, svc.RevokeInvitation(ctx, uuid.New()), domain.ErrForbidden)
	name := "X"
	_, err = svc.UpdateTenant(ctx, domain.SettingsChange{Name: &name}, 1)
	require.ErrorIs(t, err, domain.ErrForbidden)
}
