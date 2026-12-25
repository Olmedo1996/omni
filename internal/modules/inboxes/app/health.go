package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

// HealthView is the health of an inbox's connection (spec 0023 §7), for administrators.
type HealthView struct {
	integrations.HealthView
	// Active says whether the connection is active: a disconnected one is never checked.
	Active            bool
	SilenceAlertHours *int
	// PreviousTokenUntil is until when the previous webhook token keeps working, if any.
	PreviousTokenUntil *time.Time
}

// Health returns the health of an inbox's connection (permission inboxes.manage).
//
// Errors: domain.ErrNotFound.
func (s *Service) Health(ctx context.Context, id uuid.UUID) (HealthView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return HealthView{}, err
	}
	var out HealthView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		in, err := s.d.Repo.Get(ctx, a.TenantID, id)
		if err != nil {
			return err
		}
		c, err := s.d.Connections.Get(ctx, in.ConnectionID)
		if err != nil {
			return translate(err)
		}
		h, err := s.d.Connections.Health(ctx, in.ConnectionID)
		if err != nil {
			return translate(err)
		}
		out = HealthView{HealthView: h, Active: c.Status == integrations.StatusActive, SilenceAlertHours: in.SilenceAlertHours}
		if out.Active {
			out.PreviousTokenUntil, err = s.d.Connections.PreviousTokenUntil(ctx, in.ConnectionID)
		}
		return err
	})
	return out, err
}

// CheckHealth asks for a health check of the inbox's connection now (permission
// inboxes.manage). It is queued; the result arrives as inbox.health_changed if the state
// changes, and on the next read of Health anyway.
//
// Errors: domain.ErrNotFound, domain.ErrArchived, domain.ErrNotConnected,
// *domain.CheckTooSoonError.
func (s *Service) CheckHealth(ctx context.Context, id uuid.UUID) error {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return err
	}
	var conn uuid.UUID
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		in, err := s.d.Repo.Get(ctx, a.TenantID, id)
		if err != nil {
			return err
		}
		if in.Archived() {
			return domain.ErrArchived
		}
		conn = in.ConnectionID
		return translateHealth(s.d.Connections.RequestCheckTx(ctx, in.ConnectionID))
	})
	if err != nil {
		return err
	}
	s.event(ctx, "connection.health_check_requested", "ok", a, id, conn, "")
	return nil
}

// Rotation is the result of changing the webhook URL of an inbox.
type Rotation struct {
	WebhookURL string
	// VerifyToken is set for providers that check the webhook with a token (WhatsApp).
	VerifyToken        *string
	PreviousValidUntil time.Time
	// Webhook is the new registration, for providers where omni registers the webhook.
	Webhook *integrations.WebhookRegistration
}

// RotateWebhookToken gives the inbox's connection a new webhook URL (permission
// inboxes.manage). The previous URL keeps working for a day or until the first webhook on
// the new one. For a provider where omni registers the webhook, it is registered again
// after the commit; a refusal is in the result, not an error. Same rate limit as
// connecting, because it may reach the provider.
//
// Errors: domain.ErrNotFound, domain.ErrArchived, domain.ErrNotConnected,
// domain.ErrStaleConnection (another rotation won).
func (s *Service) RotateWebhookToken(ctx context.Context, id uuid.UUID) (Rotation, error) {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return Rotation{}, err
	}
	if err := s.limit(ctx, a.TenantID); err != nil {
		return Rotation{}, err
	}
	var r integrations.Rotated
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		in, err := s.d.Repo.Get(ctx, a.TenantID, id)
		if err != nil {
			return err
		}
		if in.Archived() {
			return domain.ErrArchived
		}
		r, err = s.d.Connections.RotateWebhookTokenTx(ctx, in.ConnectionID)
		if err != nil {
			return translateHealth(err)
		}
		return audit.Record(ctx, audit.Event{Action: "inbox.webhook_token_rotated", TargetType: audit.TargetInbox, TargetID: id, TargetLabel: in.Name,
			Changes: []audit.Change{{Field: "webhook_token", Secret: true}}})
	})
	if err != nil {
		return Rotation{}, err
	}
	out := Rotation{WebhookURL: r.WebhookURL, PreviousValidUntil: r.PreviousValidUntil}
	if r.VerifyToken != "" {
		tok := r.VerifyToken
		out.VerifyToken = &tok
	}
	provider := r.Connection.Provider
	s.event(ctx, "connection.webhook_token_rotated", "ok", a, id, r.Connection.ID, provider)
	if s.d.Connections.Capabilities(provider).WebhookRegistration {
		reg, err := s.d.Connections.RegisterWebhook(ctx, r.Connection.ID)
		if err != nil {
			// The rotation is stored: the registration stays pending and can be retried.
			s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "inboxes: webhook registration after rotation not recorded",
				slog.String("tenant_id", a.TenantID.String()), slog.String("connection_id", r.Connection.ID.String()),
				slog.String("provider", provider), slog.String("error_kind", errorKind(err)))
			pending := integrations.WebhookRegistration{State: integrations.WebhookPending}
			out.Webhook = &pending
		} else {
			out.Webhook = &reg
		}
	}
	return out, nil
}

// translateHealth maps the health errors of integrations to this module's.
func translateHealth(err error) error {
	var soon *integrations.CheckTooSoonError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &soon):
		return &domain.CheckTooSoonError{RetryAfter: soon.RetryAfter}
	case errors.Is(err, integrations.ErrNotActive), errors.Is(err, integrations.ErrNotFound):
		return domain.ErrNotConnected
	case errors.Is(err, integrations.ErrStaleConnection):
		return domain.ErrStaleConnection
	}
	return err
}
