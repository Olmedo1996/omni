package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
	"github.com/Olmedo1996/omni/internal/platform/listfilter"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Spec 0059: the contacts a campaign reaches, by a filter of the contacts list (spec 0038).

// AudienceContact is what a campaign needs of a contact.
type AudienceContact struct {
	ID                 uuid.UUID
	Name, Email, Phone *string
	Consent            string
	Blocked            bool
	CustomAttributes   map[string]any
}

// AudienceCounts are how the contacts of a filter stand for a campaign. Deleted and merged
// contacts are never counted.
type AudienceCounts struct {
	Total, Blocked, NoPhone, NoEmail int
	// By consent, among those not blocked.
	Granted, Unknown, Revoked int
	// Sendable by phone or email for each consent mode: granted only, or every one not revoked.
	PhoneGranted, PhoneNotRevoked int
	EmailGranted, EmailNotRevoked int
}

// AudienceAfter is where the next page of an audience starts.
type AudienceAfter = uuid.UUID

// filterFor compiles a filter in the transaction of ctx with the types of the custom attributes.
func (s *Service) filterFor(ctx context.Context, f listfilter.Filter) (*AdvancedFilter, error) {
	adv := &AdvancedFilter{Filter: f, Now: s.now(), Attributes: map[string]customattrs.Field{}}
	if s.d.Types != nil {
		var err error
		if adv.Attributes, err = s.d.Types.TypesTx(ctx, customattrs.ModelContact); err != nil {
			return nil, err
		}
	}
	return adv, nil
}

// Audience returns, in id order, up to limit contacts of the filter after the id given, in the
// transaction of ctx. It checks no permission: the campaigns module calls it for a campaign
// of the company of ctx.
func (s *Service) Audience(ctx context.Context, f listfilter.Filter, after uuid.UUID, limit int) ([]AudienceContact, error) {
	if _, ok := ptenancy.TenantID(ctx); !ok {
		return nil, ptenancy.ErrNoTenant
	}
	adv, err := s.filterFor(ctx, f)
	if err != nil {
		return nil, err
	}
	return s.d.Repo.Audience(ctx, adv, after, limit)
}

// CountAudience counts the contacts of the filter, in the transaction of ctx.
func (s *Service) CountAudience(ctx context.Context, f listfilter.Filter) (AudienceCounts, error) {
	if _, ok := ptenancy.TenantID(ctx); !ok {
		return AudienceCounts{}, ptenancy.ErrNoTenant
	}
	adv, err := s.filterFor(ctx, f)
	if err != nil {
		return AudienceCounts{}, err
	}
	return s.d.Repo.CountAudience(ctx, adv)
}

// ContactForCampaign reads one contact as a campaign sends to it, in the transaction of ctx,
// locked against a change of consent until the message is recorded. false when it is gone.
func (s *Service) ContactForCampaign(ctx context.Context, id uuid.UUID) (AudienceContact, bool, error) {
	c, err := s.d.Repo.GetContact(ctx, id, LockShare)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return AudienceContact{}, false, nil
		}
		return AudienceContact{}, false, err
	}
	if c.IsDeleted() || c.IsMerged() {
		return AudienceContact{}, false, nil
	}
	return AudienceContact{ID: c.ID, Name: c.Name, Email: c.Email, Phone: c.Phone, Consent: c.MarketingConsent,
		Blocked: c.IsBlocked(), CustomAttributes: c.CustomAttributes}, true, nil
}
