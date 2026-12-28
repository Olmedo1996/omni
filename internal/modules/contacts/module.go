package contacts

import (
	"context"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts/app"
	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
)

// authAdapter is the app.Authorizer over the tenancy module: it translates the
// permissions of this module into tenancy's and tells who may see deleted contacts.
type authAdapter struct{}

var _ app.Authorizer = authAdapter{}

var tenancyPerm = map[app.Perm]tenancy.Permission{
	app.PermRead:   tenancy.PermContactsRead,
	app.PermWrite:  tenancy.PermContactsWrite,
	app.PermBlock:  tenancy.PermContactsBlock,
	app.PermDelete: tenancy.PermContactsDelete,
	app.PermErase:  tenancy.PermContactsErase,
	app.PermMerge:  tenancy.PermContactsMerge,
	// Spec 0065: the contact settings are company settings.
	app.PermSettings: tenancy.PermTenantUpdate,
}

func (authAdapter) Authorize(ctx context.Context, p app.Perm) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, tenancyPerm[p]) // returns an *httpx.Error as is
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: m.TenantID, UserID: m.UserID, CanSeeDeleted: m.Can(tenancy.PermContactsDelete)}, nil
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
		out[id] = app.User{DisplayName: u.DisplayName}
	}
	return out, nil
}
