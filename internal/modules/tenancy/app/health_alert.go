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

// Kinds of health alert emails (spec 0023 §6).
const (
	HealthAlertProblem   = "problem"
	HealthAlertRecovered = "recovered"
	// HealthAlertWebhookPaused: an outgoing webhook was paused after three days of failures
	// (spec 0043). InboxID and InboxName are then the webhook's id and name.
	HealthAlertWebhookPaused = "webhook_paused"
)

// HealthAlert is a change of the health of an inbox's connection that the administrators
// of the company hear about by email. Reasons are fixed codes, never provider text.
type HealthAlert struct {
	InboxID   uuid.UUID
	InboxName string
	Kind      string
	Reasons   []string
}

// HealthAlertEmail is the content of one health alert email.
type HealthAlertEmail struct {
	To         string
	TenantName string
	InboxName  string
	Kind       string
	Reasons    []string
	Link       string
}

// HealthAlertEnqueuer enqueues one health alert email for one administrator in the
// transaction of ctx.
type HealthAlertEnqueuer interface {
	EnqueueHealthAlert(ctx context.Context, tenantID, userID uuid.UUID, a HealthAlert) error
}

// HealthMailer renders and sends a health alert email in locale.
type HealthMailer interface {
	SendHealthAlert(ctx context.Context, locale string, e HealthAlertEmail) error
}

// EnqueueHealthAlertsTx enqueues the health alert email for each administrator of the
// company of ctx, in its transaction, so the emails exist only if the change commits.
func (s *Service) EnqueueHealthAlertsTx(ctx context.Context, a HealthAlert) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	if a.Kind != HealthAlertProblem && a.Kind != HealthAlertRecovered && a.Kind != HealthAlertWebhookPaused {
		return errors.New("tenancy: unknown health alert")
	}
	if s.d.HealthEnqueuer == nil {
		return errors.New("tenancy: no jobs client to enqueue the health alert")
	}
	members, err := s.d.Memberships.List(ctx, tenant)
	if err != nil {
		return err
	}
	for _, m := range members {
		if m.Role != domain.RoleAdmin {
			continue
		}
		if err := s.d.HealthEnqueuer.EnqueueHealthAlert(ctx, tenant, m.UserID, a); err != nil {
			return err
		}
	}
	return nil
}

// SendHealthAlert is the work of the tenancy.send_health_alert job: it sends the email to
// the person if they are still an administrator with a verified address. Data is read in
// a transaction; the email goes out after it (no network inside a transaction).
func (s *Service) SendHealthAlert(ctx context.Context, tenantID, userID uuid.UUID, a HealthAlert) error {
	err := s.sendHealthAlert(ctx, tenantID, userID, a)
	r := "ok"
	switch {
	case errors.Is(err, ErrNothingToSend):
		r = "skipped"
	case err != nil:
		r = "error"
	}
	count(ctx, healthAlertsTotal, attribute.String("kind", a.Kind), attribute.String("result", r))
	return err
}

func (s *Service) sendHealthAlert(ctx context.Context, tenantID, userID uuid.UUID, a HealthAlert) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenantID {
		return ErrJobTenantMismatch
	}
	if s.d.HealthMailer == nil {
		return errors.New("tenancy: no mailer for health alerts")
	}
	var (
		email  HealthAlertEmail
		locale string
	)
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		m, err := s.d.Memberships.Get(ctx, tenantID, userID)
		switch {
		case errors.Is(err, domain.ErrNotFound):
			return ErrNothingToSend
		case err != nil:
			return err
		case m.Role != domain.RoleAdmin:
			return ErrNothingToSend
		}
		users, err := s.d.Identity.UsersByIDsTx(ctx, []uuid.UUID{userID})
		if err != nil {
			return err
		}
		u, ok := users[userID]
		if !ok || !u.EmailVerified || u.Email == "" {
			return ErrNothingToSend
		}
		t, err := s.d.Tenants.Get(ctx, tenantID)
		if err != nil {
			return err
		}
		locale = u.Locale
		if locale == "" {
			locale = t.DefaultLocale
		}
		link := s.d.PublicURL + "/settings/inboxes/" + url.PathEscape(a.InboxID.String()) + "?tab=health"
		if a.Kind == HealthAlertWebhookPaused {
			link = s.d.PublicURL + "/settings/integrations?tab=webhooks"
		}
		email = HealthAlertEmail{
			To: u.Email, TenantName: t.Name, InboxName: a.InboxName, Kind: a.Kind, Reasons: a.Reasons, Link: link,
		}
		return nil
	})
	if err != nil {
		return err
	}
	return s.d.HealthMailer.SendHealthAlert(ctx, locale, email)
}
