package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/campaigns/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Paths of an unsubscribe link (spec 0059 PR 2): the page a person opens from the mail, and the
// address a mail client posts to for a one-click unsubscribe (RFC 8058).
const (
	UnsubscribePagePath = "/unsubscribe/"
	UnsubscribeAPIPath  = "/api/public/v1/unsubscribe/"
)

// mailFor fills the mail of one recipient and gives it its unsubscribe link, in the
// transaction of ctx. missing names a field of the contact the text needs and lacks.
func (s *Service) mailFor(ctx context.Context, c domain.Campaign, r Recipient, rc domain.Recipient, tenant uuid.UUID, now time.Time) (CampaignEmail, string, error) {
	subject, missing := domain.Render(c.EmailSubject, rc)
	if missing != "" {
		return CampaignEmail{}, missing, nil
	}
	body, missing := domain.Render(c.EmailBody, rc)
	if missing != "" {
		return CampaignEmail{}, missing, nil
	}
	fresh, err := domain.NewUnsubscribeToken(s.d.Random, tenant)
	if err != nil {
		return CampaignEmail{}, "", err
	}
	// A retry keeps the token of the first try: its mail may already be out with that link.
	token, err := s.d.Repo.UnsubscribeToken(ctx, r.ID, fresh, now)
	if err != nil {
		return CampaignEmail{}, "", err
	}
	base := strings.TrimRight(s.d.PublicURL, "/")
	return CampaignEmail{
		Inbox: c.InboxID, Contact: r.ContactID, Subject: subject, Body: body,
		ListUnsubscribe: base + UnsubscribeAPIPath + token, UnsubscribePage: base + UnsubscribePagePath + token,
		ClientID: domain.ClientID(c.ID, r.ContactID), CampaignName: c.Name,
	}, "", nil
}

// Unsubscription is what the unsubscribe page shows: whether the contact still receives
// campaigns. Never who the contact is.
type Unsubscription struct {
	Unsubscribed bool
}

// byToken opens the transaction of the token's company and finds its recipient.
func (s *Service) byToken(ctx context.Context, raw string, fn func(ctx context.Context, u Unsubscribed) error) error {
	tenant, err := domain.TokenTenant(raw)
	if err != nil {
		return domain.ErrNotFound
	}
	ctx = ptenancy.WithTenantID(ctx, tenant)
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		u, err := s.d.Repo.ByUnsubscribe(ctx, raw)
		if err != nil {
			return err
		}
		return fn(ctx, u)
	})
}

// UnsubscribeStatus reads where the contact of a link stands, changing nothing: a link
// scanner that opens the page must not unsubscribe anyone.
func (s *Service) UnsubscribeStatus(ctx context.Context, token string) (Unsubscription, error) {
	var out Unsubscription
	err := s.byToken(ctx, token, func(ctx context.Context, u Unsubscribed) error {
		ct, ok, err := s.d.Contacts.ContactForCampaign(ctx, u.ContactID)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrNotFound
		}
		out.Unsubscribed = ct.Consent == "revoked"
		return nil
	})
	return out, err
}

// Unsubscribe takes the contact of a link off marketing: the press of the page's button or a
// mail client's one-click post. Doing it twice is the same as once.
func (s *Service) Unsubscribe(ctx context.Context, token string) (Unsubscription, error) {
	err := s.byToken(ctx, token, func(ctx context.Context, u Unsubscribed) error {
		_, err := s.d.Contacts.SystemConsent(ctx, u.ContactID, "revoked", "email_link")
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("campaigns: unsubscribe: %w", err)
		}
		unsubscribes.Add(ctx, 1)
		return nil
	})
	if err != nil {
		return Unsubscription{}, err
	}
	return Unsubscription{Unsubscribed: true}, nil
}
