package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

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

	var out Received
	out.Events = len(events)
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, conn.TenantID), func(ctx context.Context) error {
		out.Duplicates = 0
		for _, e := range events {
			raw, err := json.Marshal(e)
			if err != nil {
				return err
			}
			receiptID := s.d.IDs.New()
			fresh, err := s.d.Repo.InsertReceipt(ctx, NewReceipt{
				ID: receiptID, ConnectionID: conn.ID, EventID: e.EventID, Kind: e.Kind, Event: raw, Now: now,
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
	return out, nil
}
