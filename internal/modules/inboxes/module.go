package inboxes

import (
	"context"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/modules/inboxes/app"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
)

// authAdapter is the app.Authorizer over the tenancy module: it translates the
// permissions of this module into tenancy's and tells admins from the rest.
type authAdapter struct{}

var _ app.Authorizer = authAdapter{}

func (authAdapter) Authorize(ctx context.Context, p app.Perm) (app.Actor, error) {
	perm := tenancy.PermInboxesRead
	if p == app.PermManage {
		perm = tenancy.PermInboxesManage
	}
	m, err := tenancy.Authorize(ctx, perm) // returns an *httpx.Error as is
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: m.TenantID, UserID: m.UserID, Admin: m.Role.Can(tenancy.PermInboxesManage)}, nil
}

// tenantsAdapter is the app.Tenants port over the tenancy module.
type tenantsAdapter struct{ m *tenancy.Module }

var _ app.Tenants = tenantsAdapter{}

func (a tenantsAdapter) LockTenantTx(ctx context.Context) error { return a.m.LockTenantTx(ctx) }

func (a tenantsAdapter) RolesByUsersTx(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	roles, err := a.m.RolesByUsersTx(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]string, len(roles))
	for id, r := range roles {
		out[id] = string(r)
	}
	return out, nil
}

// usersAdapter is the app.Users port over the identity module.
type usersAdapter struct{ m *identity.Module }

var _ app.Users = usersAdapter{}

func (a usersAdapter) UsersByIDsTx(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]app.User, error) {
	us, err := a.m.UsersByIDsTx(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]app.User, len(us))
	for id, u := range us {
		out[id] = app.User{DisplayName: u.DisplayName, Email: u.Email}
	}
	return out, nil
}
