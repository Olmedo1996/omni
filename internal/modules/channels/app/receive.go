package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/channels/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Errors of the service itself.
var (
	ErrDuplicateAdapter = errors.New("channels: adapter already registered")
	ErrNoReceipt        = errors.New("channels: receipt not found")
)

// Received says what a webhook did.
type Received struct {
	Events     int // events in the body
	Duplicates int // already received before
	// Answer is the body the provider takes back, when its adapter is a WebhookAnswerer and
	// has something to say; nil for the usual summary.
	Answer []byte
}

// WebhookAnswerer is implemented by an adapter whose provider reads the answer to its
// webhook (Telegram runs one Bot API call from it, spec 0062). It is pure: no network.
type WebhookAnswerer interface {
	WebhookAnswer(events []domain.InboundEvent) []byte
}

// Receive handles one webhook: it finds the connection by token, rate limits it, verifies
// the signature and stores a receipt per event together with the job that processes it,
// all in one transaction, and returns without doing the work (the provider is waiting).
// A repeated event is not an error: it is counted and nothing else happens.
func (s *Service) Receive(ctx context.Context, provider, token string, header http.Header, body []byte) (Received, error) {
	conn, creds, err := s.d.Resolver.ResolveWebhookSecrets(ctx, token)
	switch {
	case errors.Is(err, domain.ErrUnknownWebhook):
		return Received{}, domain.ErrUnknownWebhook
	case err != nil:
		s.d.Logger.LogAttrs(ctx, slog.LevelError, "channels: cannot resolve webhook", slog.String("provider", provider))
		return Received{}, domain.ErrUnavailable
	}
	adapter, ok := s.adapters[conn.Provider]
	if conn.Provider != provider || !ok {
		return Received{}, domain.ErrUnknownWebhook
	}
	if s.d.Limiter != nil {
		if allowed, retry := s.d.Limiter.Allow(ctx, PolicyWebhook, conn.ID.String()); !allowed {
			return Received{}, &domain.RateLimitedError{RetryAfter: retry}
		}
	}
	now := s.d.Clock.Now()
	events, err := adapter.Receive(creds, header, body, now)
	if err != nil {
		attrs := []slog.Attr{slog.String("tenant_id", conn.TenantID.String()), slog.String("connection_id", conn.ID.String()), slog.String("provider", provider)}
		if errors.Is(err, domain.ErrUnauthorized) || errors.Is(err, domain.ErrBadSignature) ||
			errors.Is(err, domain.ErrBadTimestamp) || errors.Is(err, domain.ErrStaleTimestamp) {
			s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "channels: webhook rejected: bad signature", attrs...)
			return Received{}, domain.ErrUnauthorized
		}
		s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "channels: webhook rejected: malformed", attrs...)
		return Received{}, domain.ErrMalformed
	}

	events = dropForeign(ctx, conn, events)
	var out Received
	out.Events = len(events)
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, conn.TenantID), func(ctx context.Context) error {
		out.Duplicates = 0
		for i := range events {
			e := &events[i]
			// Spec 0066: the receipt never holds the sensitive data.
			if err := s.redact(ctx, e); err != nil {
				return err
			}
			raw, err := json.Marshal(e)
			if err != nil {
				return err
			}
			receiptID := s.d.IDs.New()
			fresh, err := s.d.Repo.InsertReceipt(ctx, NewReceipt{
				ID: receiptID, ConnectionID: conn.ID, EventID: e.EventID, Kind: e.Kind, Event: raw, Now: now,
				ViaPreviousToken: conn.ViaPreviousToken,
			})
			if err != nil {
				return err
			}
			if !fresh {
				out.Duplicates++
				continue
			}
			if err := s.d.Enqueuer.EnqueueProcess(ctx, conn.TenantID, receiptID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		s.d.Logger.LogAttrs(ctx, slog.LevelError, "channels: cannot store webhook", slog.String("connection_id", conn.ID.String()))
		return Received{}, domain.ErrUnavailable
	}
	if a, ok := adapter.(WebhookAnswerer); ok {
		out.Answer = a.WebhookAnswer(events)
	}
	return out, nil
}

// dropForeign removes the events addressed to another account of the provider than the
// connection's. The connection was found by the URL token, so such an event is either a
// misconfigured app at the provider or someone replaying a body elsewhere: it is counted
// and never looked up under another connection.
func dropForeign(ctx context.Context, conn Connection, events []domain.InboundEvent) []domain.InboundEvent {
	if conn.ExternalID == "" {
		return events
	}
	kept := events[:0]
	for _, e := range events {
		if e.AccountRef != "" && e.AccountRef != conn.ExternalID {
			foreignEvents.Add(ctx, 1, metric.WithAttributes(attribute.String("provider", conn.Provider)))
			continue
		}
		kept = append(kept, e)
	}
	return kept
}

// Handshaker is implemented by an adapter whose provider checks the webhook URL with a GET
// before sending events (Meta's hub.challenge). urlToken is the token of the URL, already
// matched to an active connection; it returns the body to answer with.
type Handshaker interface {
	Handshake(urlToken string, query map[string][]string) (string, bool)
}

// Handshake answers a provider's subscription check of a webhook URL. It is rate limited
// like the webhooks themselves. An unknown token, provider or one without a handshake is
// ErrUnknownWebhook; a check that does not match is ErrHandshakeRefused.
func (s *Service) Handshake(ctx context.Context, provider, token string, query map[string][]string) (string, error) {
	conn, _, err := s.d.Resolver.ResolveWebhookSecrets(ctx, token)
	switch {
	case errors.Is(err, domain.ErrUnknownWebhook):
		return "", domain.ErrUnknownWebhook
	case err != nil:
		return "", domain.ErrUnavailable
	}
	h, ok := s.adapters[conn.Provider].(Handshaker)
	if conn.Provider != provider || !ok {
		return "", domain.ErrUnknownWebhook
	}
	if s.d.Limiter != nil {
		if allowed, retry := s.d.Limiter.Allow(ctx, PolicyWebhook, conn.ID.String()); !allowed {
			return "", &domain.RateLimitedError{RetryAfter: retry}
		}
	}
	out, ok := h.Handshake(token, query)
	if !ok {
		s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "channels: webhook handshake refused",
			slog.String("connection_id", conn.ID.String()), slog.String("provider", provider))
		return "", domain.ErrHandshakeRefused
	}
	return out, nil
}
