package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"

	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// AutoResolveKind names the automatic close in the history of a conversation (spec 0082).
const AutoResolveKind = "auto_resolve"

// AutoResolveBatch bounds the conversations one inbox closes in one run, so a company that
// turns it on with a long history closes it over several runs, the oldest first.
const AutoResolveBatch = 100

// AutoResolve closes the idle conversations of every inbox that asks for it, company by
// company (spec 0082 §6). It is the periodic job; each conversation is checked again under its
// lock, so two runs never close one twice.
func (s *Service) AutoResolve(ctx context.Context) error {
	var tenants []uuid.UUID
	err := s.d.Tx.WithoutTenant(ctx, "automations: list companies for auto resolve", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.TenantIDs(ctx)
		return err
	})
	if err != nil {
		return err
	}
	var errs []error
	for _, t := range tenants {
		if err := s.autoResolve(ptenancy.WithTenantID(ctx, t)); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *Service) autoResolve(ctx context.Context) error {
	var inboxes []AutoResolveInbox
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		inboxes, err = s.d.Repo.AutoResolveInboxes(ctx)
		return err
	}); err != nil || len(inboxes) == 0 {
		return err
	}
	run := Run{RuleName: AutoResolveKind}
	now := s.now()
	for _, in := range inboxes {
		before := now.Add(-time.Duration(in.Hours) * time.Hour)
		var due []uuid.UUID
		if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
			var err error
			due, err = s.d.Conversations.AutoResolveDue(ctx, run, in.InboxID, before, in.Waiting, AutoResolveBatch)
			return err
		}); err != nil {
			return err
		}
		for _, id := range due {
			done, err := s.d.Conversations.AutoResolve(ctx, run, id, before, in.Waiting, in.Message)
			if err != nil {
				// One conversation that fails does not hold back the others; the next run retries it.
				s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "auto resolve failed",
					slog.String("conversation_id", id.String()), slog.String("error", err.Error()))
				continue
			}
			if done {
				autoResolved.Add(ctx, 1)
			}
		}
	}
	return nil
}
