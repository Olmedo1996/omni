package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/channels/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Process handles one receipt: it finds or creates the contact of the sender and discards
// what must not enter (blocked contact, our own echoes), handing the rest to the Sink, all
// in one transaction with the receipt. It is idempotent: a receipt that is not pending is
// left alone, and the row lock makes two workers on the same receipt take turns.
// The company of ctx (the job's metadata) must be the one of the args.
func (s *Service) Process(ctx context.Context, tenantID, receiptID uuid.UUID) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenantID {
		return domain.ErrJobTenantMismatch
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		r, err := s.d.Repo.LockReceipt(ctx, receiptID)
		switch {
		case errors.Is(err, ErrNoReceipt):
			return nil // another company's id or a purged receipt: nothing to do
		case err != nil:
			return fmt.Errorf("channels: lock receipt: %w", err)
		case r.Status != domain.ReceiptPending:
			return nil
		}
		status, outcome, err := s.decide(ctx, r)
		if errors.Is(err, domain.ErrNotYet) {
			if s.d.Clock.Now().Sub(r.Event.OccurredAt) < domain.NotYetWindow {
				// Rolls the transaction back: the receipt stays pending for the next try.
				return &domain.SnoozeError{After: domain.NotYetRetry}
			}
			status, outcome, err = domain.ReceiptDiscarded, domain.OutcomeUnknownMessage, nil
		}
		if err != nil {
			return err
		}
		if err := s.d.Repo.FinishReceipt(ctx, r.ID, status, outcome, s.d.Clock.Now()); err != nil {
			return fmt.Errorf("channels: finish receipt: %w", err)
		}
		s.d.Logger.LogAttrs(ctx, slog.LevelDebug, "channels: receipt processed",
			slog.String("receipt_id", r.ID.String()), slog.String("kind", string(r.Kind)), slog.String("outcome", outcome))
		return nil
	})
}

func (s *Service) decide(ctx context.Context, r Receipt) (status, outcome string, err error) {
	switch r.Kind {
	case domain.KindMessage, domain.KindStatus, domain.KindReaction, domain.KindEcho, domain.KindEdit, domain.KindCall:
		// An echo is a message the account sent: the copy of one of omni's, or one written
		// in the provider's own app (spec 0051 §5.4). The Sink tells them apart.
	default:
		return domain.ReceiptDiscarded, domain.OutcomeUnsupported, nil
	}
	if r.Event.Comment != nil {
		if f, ok := s.d.Sink.(CommentFilter); ok {
			takes, err := f.TakesComments(ctx, r.ConnectionID)
			if err != nil {
				return "", "", fmt.Errorf("channels: comments of the inbox: %w", err)
			}
			if !takes {
				return domain.ReceiptDiscarded, domain.OutcomeCommentsOff, nil
			}
		}
	}
	in := ResolveInput{ConnectionID: r.ConnectionID, ExternalID: r.Event.ContactRef, ProfileName: r.Event.ContactName,
		MatchPhone: r.Event.ContactPhone, PhoneProved: r.Event.ContactPhone != ""}
	if r.Event.Email != nil {
		in.MatchEmail = r.Event.Email.From
	}
	// A comment is public: it does not open the window of direct messages (spec 0061 §5).
	if r.Kind == domain.KindMessage && r.Event.Comment == nil {
		in.InboundAt = r.Event.OccurredAt
	}
	res, err := s.d.Contacts.ResolveByIdentity(ctx, in)
	if err != nil {
		return "", "", fmt.Errorf("channels: resolve contact: %w", err)
	}
	if res.Blocked {
		return domain.ReceiptDiscarded, domain.OutcomeContactBlocked, nil
	}
	if s.d.Sink != nil {
		a := Accepted{ReceiptID: r.ID, ConnectionID: r.ConnectionID, ContactID: res.ContactID, Event: r.Event,
			Age: s.d.Clock.Now().Sub(r.Event.OccurredAt)}
		if err := s.d.Sink.Accept(ctx, a); err != nil {
			if errors.Is(err, domain.ErrOwnEcho) {
				return domain.ReceiptDiscarded, domain.OutcomeOwnEcho, nil
			}
			if errors.Is(err, domain.ErrNotYet) {
				return "", "", domain.ErrNotYet
			}
			return "", "", fmt.Errorf("channels: accept event: %w", err)
		}
	}
	return domain.ReceiptProcessed, domain.OutcomeAccepted, nil
}

// GiveUp marks a receipt as failed after its job ran out of attempts, so it is visible
// (diagnostics and replay, spec 0017) instead of pending forever. It never overwrites a
// receipt that was processed.
func (s *Service) GiveUp(ctx context.Context, tenantID, receiptID uuid.UUID) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenantID {
		return domain.ErrJobTenantMismatch
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		r, err := s.d.Repo.LockReceipt(ctx, receiptID)
		if errors.Is(err, ErrNoReceipt) || (err == nil && r.Status != domain.ReceiptPending) {
			return nil
		}
		if err != nil {
			return err
		}
		return s.d.Repo.FinishReceipt(ctx, r.ID, domain.ReceiptFailed, domain.OutcomeRetriesOut, s.d.Clock.Now())
	})
}
