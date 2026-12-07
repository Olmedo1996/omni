package app

import (
	"context"
	"errors"
	"net/url"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Errors of the invitation job.
var (
	// ErrNothingToSend: the invitation was accepted, revoked or expired; the job ends.
	ErrNothingToSend = errors.New("tenancy: invitation no longer open")
	// ErrJobTenantMismatch: the company of the job's metadata is not the one of its args;
	// the job is cancelled without retries.
	ErrJobTenantMismatch = errors.New("tenancy: job tenant does not match its args")
)

// SendInvitation is the work of the tenancy.send_invitation job (spec 0004 §4 "Invitar",
// step 4): in a transaction of the company it makes a new token and stores its hash
// (the previous link stops working), then commits, and only then sends the email in the
// company's language, outside the transaction. A retry after an SMTP failure makes
// another link, so only the last one sent works.
func (s *Service) SendInvitation(ctx context.Context, tenantID, invitationID uuid.UUID) error {
	err := s.sendInvitation(ctx, tenantID, invitationID)
	r := "ok"
	switch {
	case errors.Is(err, ErrNothingToSend):
		r = "skipped"
	case err != nil:
		r = "error"
	}
	count(ctx, invitationsTotal, attribute.String("event", "sent"), attribute.String("result", r))
	return err
}

func (s *Service) sendInvitation(ctx context.Context, tenantID, invitationID uuid.UUID) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenantID {
		return ErrJobTenantMismatch
	}
	var email InvitationEmail
	var locale string
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		now := s.now()
		inv, err := s.d.Invitations.Get(ctx, tenantID, invitationID)
		switch {
		case errors.Is(err, domain.ErrNotFound):
			return ErrNothingToSend
		case err != nil:
			return err
		case inv.Status(now) != domain.InvitationPending:
			return ErrNothingToSend
		}
		secret, err := s.d.Secrets.New()
		if err != nil {
			return err
		}
		tok, err := domain.NewInvitationToken(tenantID, secret)
		if err != nil {
			return err
		}
		ok, err := s.d.Invitations.SetToken(ctx, tenantID, invitationID, tok.Hash(), now)
		switch {
		case err != nil:
			return err
		case !ok:
			return ErrNothingToSend
		}
		t, err := s.d.Tenants.Get(ctx, tenantID)
		if err != nil {
			return err
		}
		email = InvitationEmail{
			To: inv.Email, TenantName: t.Name, Role: inv.Role, ExpiresAt: inv.ExpiresAt,
			Link: s.d.PublicURL + "/invite?" + url.Values{"token": {tok.Value}}.Encode(),
		}
		locale = t.DefaultLocale
		if inv.InvitedBy != nil {
			users, err := s.d.Identity.UsersByIDsTx(ctx, []uuid.UUID{*inv.InvitedBy})
			if err != nil {
				return err
			}
			email.InviterName = users[*inv.InvitedBy].DisplayName
		}
		return nil
	})
	if err != nil {
		return err
	}
	return s.d.Mailer.SendInvitation(ctx, locale, email)
}
