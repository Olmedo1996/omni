package app

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// CreateTenantInput is a new company. Missing locale and time zone come from the
// creator's profile.
type CreateTenantInput struct {
	Name          string
	DefaultLocale *string
	TimeZone      *string
}

// CreateTenant creates a company with the authenticated user as admin and makes it the
// active company of the session (spec 0004 §4 "Crear empresa").
//
// Errors: domain.ErrTenantCreationDisabled, domain.ErrEmailNotVerified (403),
// *domain.ValidationError (422), *domain.RateLimitedError (429).
func (s *Service) CreateTenant(ctx context.Context, a Actor, in CreateTenantInput) (ActiveTenant, error) {
	t, err := s.createTenant(ctx, a, in)
	s.securityEvent(ctx, Event{Name: "tenant.created", Result: result(err), TenantID: t.ID, Actor: a.UserID})
	if err == nil {
		count(ctx, tenantsCreatedTotal, attribute.String("via", "signup"))
	}
	return t, err
}

func (s *Service) createTenant(ctx context.Context, a Actor, in CreateTenantInput) (ActiveTenant, error) {
	if !s.d.TenantCreationEnabled {
		return ActiveTenant{}, domain.ErrTenantCreationDisabled
	}
	var me User
	err := s.d.Tx.WithoutTenant(ctx, "tenancy.create_tenant.user", func(ctx context.Context) error {
		users, err := s.d.Identity.UsersByIDsTx(ctx, []uuid.UUID{a.UserID})
		me = users[a.UserID]
		return err
	})
	switch {
	case err != nil:
		return ActiveTenant{}, err
	case !me.EmailVerified:
		return ActiveTenant{}, domain.ErrEmailNotVerified
	}
	settings, err := domain.Settings{DefaultLocale: me.Locale, TimeZone: me.TimeZone}.Apply(domain.SettingsChange{
		Name: &in.Name, DefaultLocale: in.DefaultLocale, TimeZone: in.TimeZone,
	})
	if err != nil {
		return ActiveTenant{}, err
	}
	if err := s.limit(ctx, [2]string{PolicyCreatePerUser, a.UserID.String()}); err != nil {
		return ActiveTenant{}, err
	}
	t := Tenant{ID: s.d.IDs.New(), Settings: settings}
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t.ID), func(ctx context.Context) error {
		now := s.now()
		if err := s.insertTenantWithAdmin(ctx, t, a.UserID, &now, now); err != nil {
			return err
		}
		return s.d.Identity.SetActiveTenantTx(ctx, a.SessionID, a.UserID, t.ID)
	})
	if err != nil {
		return ActiveTenant{}, err
	}
	return ActiveTenant{ID: t.ID, Name: t.Name, Role: string(domain.RoleAdmin)}, nil
}

// insertTenantWithAdmin creates the company, its first admin and marks the installation
// configured (a first company by any path closes /setup), in the transaction of ctx.
func (s *Service) insertTenantWithAdmin(ctx context.Context, t Tenant, admin uuid.UUID, lastUsed *time.Time, now time.Time) error {
	if err := s.d.Tenants.Insert(ctx, t, admin, now); err != nil {
		return err
	}
	if _, err := s.d.Memberships.Insert(ctx, Membership{TenantID: t.ID, UserID: admin, Role: domain.RoleAdmin, LastUsedAt: lastUsed}, now); err != nil {
		return err
	}
	return s.d.Installation.MarkDone(ctx, now)
}
