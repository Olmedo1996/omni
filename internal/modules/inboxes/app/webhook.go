package app

import (
	"context"
	"errors"
	"log/slog"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

// afterConnect registers the webhook of a connection that was just stored (Create,
// Reconnect, ReplaceCredentials), for providers where omni registers it (spec 0021 §5.1).
// It runs after the commit, because the URL token only exists once the connection is
// stored and the provider must not be called inside a transaction. A provider that
// refuses is not an error of the change: the inbox exists, its connection tab shows why
// the registration failed and offers to try again. out gets the result.
func (s *Service) afterConnect(ctx context.Context, a Actor, provider string, out *InboxView) {
	if !s.d.Connections.Capabilities(provider).WebhookRegistration {
		return
	}
	reg, err := s.d.Connections.RegisterWebhook(ctx, out.ConnectionID)
	if err != nil {
		// Disconnected meanwhile, or the database failed: the state stays "pending" and
		// the person can retry from the connection tab.
		s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "inboxes: webhook registration not recorded",
			slog.String("tenant_id", a.TenantID.String()), slog.String("connection_id", out.ConnectionID.String()),
			slog.String("provider", provider), slog.String("error_kind", errorKind(err)))
		return
	}
	applyRegistration(out, reg)
}

func applyRegistration(out *InboxView, reg integrations.WebhookRegistration) {
	if out.Connection.Admin != nil {
		out.Connection.Admin.Webhook = &reg
	}
	if reg.Code == integrations.WebhookCredentialsRejected {
		out.Connection.CredentialsState = string(integrations.CredentialsInvalid)
	}
}

// RegisterWebhook registers the inbox's webhook URL with the provider again (permission
// inboxes.manage), after the provider refused it or the public URL changed. Same rate
// limit as connecting, because it reaches the provider.
//
// Errors: domain.ErrNotFound; domain.ErrArchived; domain.ErrNotConnected;
// domain.ErrCapabilityUnsupported for a provider whose webhook is set by hand.
func (s *Service) RegisterWebhook(ctx context.Context, id uuid.UUID) (InboxView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return InboxView{}, err
	}
	var conn uuid.UUID
	var provider string
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		inbox, err := s.d.Repo.Get(ctx, a.TenantID, id)
		if err != nil {
			return err
		}
		if inbox.Archived() {
			return domain.ErrArchived
		}
		c, err := s.d.Connections.Get(ctx, inbox.ConnectionID)
		if err != nil {
			return translate(err)
		}
		if c.Status != integrations.StatusActive {
			return domain.ErrNotConnected
		}
		conn, provider = inbox.ConnectionID, c.Provider
		return nil
	})
	if err != nil {
		return InboxView{}, err
	}
	if !s.d.Connections.Capabilities(provider).WebhookRegistration {
		return InboxView{}, domain.ErrCapabilityUnsupported
	}
	if err := s.limit(ctx, a.TenantID); err != nil {
		return InboxView{}, err
	}
	reg, err := s.d.Connections.RegisterWebhook(ctx, conn)
	switch {
	case errors.Is(err, integrations.ErrNotActive), errors.Is(err, integrations.ErrNotFound):
		return InboxView{}, domain.ErrNotConnected
	case errors.Is(err, integrations.ErrUnsupported):
		return InboxView{}, domain.ErrCapabilityUnsupported
	case err != nil:
		return InboxView{}, err
	}
	var out InboxView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		out, err = s.view(ctx, a, id)
		return err
	})
	if err != nil {
		return InboxView{}, err
	}
	result := "ok"
	if reg.State == integrations.WebhookFailed {
		result = reg.Code
	}
	s.event(ctx, "connection.webhook_registered", result, a, id, conn, provider)
	return out, nil
}

// errorKind names an error for a log line without its text.
func errorKind(err error) string {
	switch {
	case errors.Is(err, integrations.ErrNotActive), errors.Is(err, integrations.ErrNotFound):
		return "not_active"
	case errors.Is(err, integrations.ErrUnsupported):
		return "unsupported"
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return "canceled"
	}
	return "internal"
}
