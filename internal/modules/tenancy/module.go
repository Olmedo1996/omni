package tenancy

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/modules/tenancy/app"
	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
)

// identityAdapter is the app.Identity port over the identity module's public API: it
// translates identity's types and errors into tenancy's.
type identityAdapter struct{ m *identity.Module }

var _ app.Identity = identityAdapter{}

func fromIdentity(err error) error {
	var ve *identity.ValidationError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &ve):
		out := &domain.ValidationError{}
		for _, f := range ve.Fields {
			out.Fields = append(out.Fields, domain.FieldError{Field: f.Field, Code: f.Code})
		}
		return out
	case errors.Is(err, identity.ErrAccountExists):
		return domain.ErrAccountExists
	case errors.Is(err, identity.ErrBusy):
		return errors.Join(domain.ErrBusy, err)
	}
	return err
}

func (a identityAdapter) PreparePassword(ctx context.Context, email, password string) (app.PreparedPassword, error) {
	p, err := a.m.PreparePassword(ctx, email, password)
	return p, fromIdentity(err)
}

func prepared(p app.PreparedPassword) identity.PreparedPassword {
	pp, _ := p.(identity.PreparedPassword)
	return pp
}

func (a identityAdapter) CreateUserTx(ctx context.Context, u app.NewUser, p app.PreparedPassword) (uuid.UUID, error) {
	id, err := a.m.CreateUserTx(ctx, identity.NewUser(u), prepared(p))
	return id, fromIdentity(err)
}

func (a identityAdapter) CreateOrClaimUserTx(ctx context.Context, u app.NewUser, p app.PreparedPassword) (uuid.UUID, error) {
	id, err := a.m.CreateOrClaimUserTx(ctx, identity.NewUser(u), prepared(p))
	return id, fromIdentity(err)
}

func (a identityAdapter) AccountState(ctx context.Context, email string) (app.AccountState, error) {
	s, err := a.m.AccountState(ctx, email)
	return app.AccountState(s), err
}

func (a identityAdapter) UsersByIDsTx(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]app.User, error) {
	users, err := a.m.UsersByIDsTx(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]app.User, len(users))
	for id, u := range users {
		out[id] = app.User(u)
	}
	return out, nil
}

func (a identityAdapter) MFAEnabledAmongTx(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	return a.m.MFAEnabledAmongTx(ctx, ids)
}

func (a identityAdapter) ResetMFA(ctx context.Context, userID uuid.UUID) (bool, error) {
	return a.m.ResetMFA(ctx, userID)
}

func (a identityAdapter) UserIDByEmailTx(ctx context.Context, email string) (uuid.UUID, bool, error) {
	return a.m.UserIDByEmailTx(ctx, email)
}

func (a identityAdapter) SetActiveTenantTx(ctx context.Context, sessionID, userID, tenantID uuid.UUID) error {
	err := a.m.SetActiveTenantTx(ctx, sessionID, userID, tenantID)
	if errors.Is(err, identity.ErrSessionNotFound) {
		// The session was revoked during the request: as if it had none.
		return errors.Join(domain.ErrNoActiveTenant, err)
	}
	return err
}

func (a identityAdapter) ClearActiveTenantTx(ctx context.Context, userID, tenantID uuid.UUID) error {
	return a.m.ClearActiveTenantTx(ctx, userID, tenantID)
}
