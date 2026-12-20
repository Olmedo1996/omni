package sso

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/modules/sso/app"
	"github.com/Olmedo1996/omni/internal/modules/sso/domain"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/auth"
)

// authAdapter is the app.Authorizer over tenancy (auth_settings.manage) and the session.
type authAdapter struct{}

var _ app.Authorizer = authAdapter{}

func (authAdapter) AuthorizeManage(ctx context.Context) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, tenancy.PermAuthSettingsManage) // an *httpx.Error as is
	if err != nil {
		return app.Actor{}, err
	}
	a := app.Actor{TenantID: m.TenantID, UserID: m.UserID}
	if p, ok := auth.PrincipalFrom(ctx); ok {
		a.Session = sessionOf(p)
	}
	return a, nil
}

func (authAdapter) ActiveMember(ctx context.Context) (app.Actor, error) {
	m, err := tenancy.ActiveMember(ctx) // an *httpx.Error as is
	if err != nil {
		return app.Actor{}, err
	}
	a := app.Actor{TenantID: m.TenantID, UserID: m.UserID}
	if p, ok := auth.PrincipalFrom(ctx); ok {
		a.Session = sessionOf(p)
	}
	return a, nil
}

// identityAdapter is the app.Identity port over the identity module.
type identityAdapter struct{ m *identity.Module }

var _ app.Identity = identityAdapter{}

func (a identityAdapter) OIDCUserTx(ctx context.Context, providerID uuid.UUID, subject string) (uuid.UUID, bool, error) {
	return a.m.OIDCUserTx(ctx, providerID, subject)
}

func (a identityAdapter) UserByEmailTx(ctx context.Context, email string) (app.User, bool, error) {
	u, ok, err := a.m.UserByEmailTx(ctx, email)
	return app.User{ID: u.ID, Email: u.Email, EmailVerified: u.EmailVerified}, ok, err
}

func (a identityAdapter) CreateUserTx(ctx context.Context, u app.NewUser) (uuid.UUID, error) {
	id, err := a.m.CreateSSOUserTx(ctx, identity.SSOUser{Email: u.Email, DisplayName: u.DisplayName, Locale: u.Locale})
	if errors.Is(err, identity.ErrAccountExists) {
		return uuid.Nil, app.ErrUserRace
	}
	return id, err
}

func (a identityAdapter) ClaimUnconfirmedTx(ctx context.Context, userID uuid.UUID) error {
	return a.m.ClaimUnconfirmedForSSOTx(ctx, userID)
}

func (a identityAdapter) LinkTx(ctx context.Context, userID, providerID uuid.UUID, subject string) error {
	err := a.m.LinkOIDCTx(ctx, userID, providerID, subject)
	if errors.Is(err, identity.ErrIdentityTaken) {
		return app.ErrIdentityTaken
	}
	return err
}

func (a identityAdapter) OpenSessionTx(ctx context.Context, userID, tenantID, providerID uuid.UUID, c app.Client) (app.Session, error) {
	s, err := a.m.OpenSSOSessionTx(ctx, userID, tenantID, providerID, identity.Client{UserAgent: c.UserAgent, IP: c.IP})
	return app.Session{ID: s.SessionID, Token: s.Token}, err
}

func (a identityAdapter) CountLinkedTx(ctx context.Context, providerID uuid.UUID) (int64, error) {
	return a.m.CountOIDCTx(ctx, providerID)
}

func (a identityAdapter) LinksTx(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	ps, _, err := a.m.OIDCLinksTx(ctx, userID)
	return ps, err
}

func (a identityAdapter) MFAEnabledAmongTx(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	return a.m.MFAEnabledAmongTx(ctx, ids)
}

// tenancyAdapter is the app.Tenancy port over the tenancy module.
type tenancyAdapter struct{ m *tenancy.Module }

var _ app.Tenancy = tenancyAdapter{}

func (a tenancyAdapter) ProvisionTx(ctx context.Context, tenantID, userID uuid.UUID, email string, s domain.Settings, mappedRole string) (app.Membership, error) {
	in := tenancy.SSOProvisionInput{TenantID: tenantID, UserID: userID, Email: email, AutoProvision: s.AutoProvision}
	var err error
	if in.DefaultRole, err = tenancy.ParseRole(s.DefaultRole); err != nil {
		return app.Membership{}, err
	}
	if mappedRole != "" {
		if in.MappedRole, err = tenancy.ParseRole(mappedRole); err != nil {
			return app.Membership{}, err
		}
	}
	m, err := a.m.ProvisionSSOMemberTx(ctx, in)
	if err != nil {
		return app.Membership{}, err
	}
	return app.Membership{How: string(m.Provisioning), Role: string(m.Role), RoleKept: m.RoleKept}, nil
}

func (a tenancyAdapter) MemberRoleTx(ctx context.Context, tenantID, userID uuid.UUID) (string, bool, error) {
	r, ok, err := a.m.MemberRoleTx(ctx, tenantID, userID)
	return string(r), ok, err
}

func (a tenancyAdapter) MemberIDsTx(ctx context.Context, tenantID uuid.UUID) ([]uuid.UUID, error) {
	return a.m.MemberIDsTx(ctx, tenantID)
}

func (a tenancyAdapter) TenantNameTx(ctx context.Context, tenantID uuid.UUID) (string, error) {
	return a.m.TenantNameTx(ctx, tenantID)
}
