package app

import (
	"context"
	"errors"
	"log/slog"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/assignments/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// RunInbox is the body of the assignment job of an inbox (spec 0027 §6). It hands out the
// waiting conversations one by one, each in its own transaction, and records why the rest
// wait. A pass repeats while it handed something out, so what arrived during the run is
// seen too; the sweep covers the rest. ctx carries the company of the job.
func (s *Service) RunInbox(ctx context.Context, tenant, inbox uuid.UUID) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenant {
		return domain.ErrJobTenantMismatch
	}
	start := s.d.Clock.Now()
	defer func() { s.m.took(ctx, s.d.Clock.Now().Sub(start)) }()
	for range domain.MaxPasses {
		ids, err := s.queue(ctx, inbox)
		if err != nil || len(ids) == 0 {
			return err
		}
		assigned := 0
		for _, id := range ids {
			ok, err := s.assignOne(ctx, inbox, id)
			if err != nil {
				return err
			}
			if ok {
				assigned++
			}
		}
		if assigned == 0 {
			return nil
		}
	}
	return nil
}

// queue reads the inbox and its queue, and marks the conversations too old to hand out.
func (s *Service) queue(ctx context.Context, inbox uuid.UUID) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		in, err := s.d.Inboxes.Get(ctx, inbox)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil || !in.AutoAssign || in.Archived {
			return err
		}
		since := s.d.Clock.Now().Add(-domain.MaxIdle)
		if err := s.d.Conversations.MarkTooOld(ctx, inbox, since); err != nil {
			return err
		}
		ids, err = s.d.Conversations.WaitingIDs(ctx, inbox, since, domain.BatchSize)
		return err
	})
	return ids, err
}

// assignOne hands out one waiting conversation, or records why it waits. The inbox row is
// locked first, then the conversation row and then the availability row of the person
// chosen: every job takes them in that order, so none waits on another in a circle, and
// two jobs that chose the same person count their load one after the other.
func (s *Service) assignOne(ctx context.Context, inbox uuid.UUID, id uuid.UUID) (bool, error) {
	assigned := false
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		// The assignments of the inbox take turns: each one ranks with the loads the one
		// before left and with the limit as it is now, not as it was when the pass began.
		in, err := s.d.Inboxes.Lock(ctx, inbox)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil || !in.AutoAssign || in.Archived {
			return err
		}
		w, found, err := s.d.Conversations.LockWaiting(ctx, id)
		if err != nil || !found {
			return err // taken by hand meanwhile, resolved, or held by someone else
		}
		conv := domain.Conversation{ReturnedBy: w.ReturnedBy}
		if w.TeamID != nil {
			conv.Team = true
			if conv.TeamAuto, conv.TeamMembers, err = s.d.Teams.AutoAssign(ctx, *w.TeamID); err != nil {
				return err
			}
		}
		cands, err := s.candidates(ctx, inbox)
		if err != nil {
			return err
		}
		now := s.d.Clock.Now()
		ranked, reason := domain.Rank(cands, conv, in.Max, now)
		for _, c := range ranked {
			ok, err := s.give(ctx, inbox, in, id, c.UserID)
			if err != nil {
				return err
			}
			if ok {
				assigned = true
				s.m.outcome(ctx, "")
				return nil
			}
			reason = domain.ReasonAllAtLimit // they filled up or left meanwhile
		}
		s.m.outcome(ctx, reason)
		return s.d.Conversations.SetWaitingReason(ctx, id, inbox, reason)
	})
	if err != nil {
		s.d.Logger.WarnContext(ctx, "auto assignment failed", slog.String("inbox_id", inbox.String()), slog.Any("error", err))
	}
	return assigned, err
}

// candidates are the members who receive the inbox automatically, with their availability
// and load.
func (s *Service) candidates(ctx context.Context, inbox uuid.UUID) ([]domain.Candidate, error) {
	users, err := s.d.Inboxes.AutoAssignMemberIDs(ctx, inbox)
	if err != nil || len(users) == 0 {
		return nil, err
	}
	av, err := s.d.Repo.List(ctx, users)
	if err != nil {
		return nil, err
	}
	loads, err := s.d.Conversations.Loads(ctx, inbox, users)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Candidate, len(av))
	for i, a := range av {
		l := loads[a.UserID]
		out[i] = domain.Candidate{Availability: a, Load: l.Total, InInbox: l.InInbox}
	}
	return out, nil
}

// give locks the person's availability, checks again that they receive and fit under the
// limit counting now, and assigns.
func (s *Service) give(ctx context.Context, inbox uuid.UUID, in Inbox, id, user uuid.UUID) (bool, error) {
	now := s.d.Clock.Now()
	if err := s.d.Repo.Ensure(ctx, []uuid.UUID{user}, now); err != nil {
		return false, err
	}
	a, err := s.d.Repo.Lock(ctx, user)
	if err != nil {
		return false, err
	}
	if !a.Receives(now) {
		return false, nil
	}
	loads, err := s.d.Conversations.Loads(ctx, inbox, []uuid.UUID{user})
	if err != nil {
		return false, err
	}
	l := loads[user]
	if !domain.UnderLimit(l.InInbox, in.Max) {
		return false, nil
	}
	if err := s.d.Conversations.AutoAssign(ctx, id, user, l.Total); err != nil {
		return false, err
	}
	return true, s.d.Repo.MarkAutoAssigned(ctx, user, now)
}

// Sweep enqueues the job of every inbox that assigns automatically and has waiting
// conversations, in every company, and records how many wait (spec 0027 §6). It covers
// people who closed the app (which has no event) and any trigger that was missed.
func (s *Service) Sweep(ctx context.Context) error {
	var tenants []uuid.UUID
	err := s.d.Tx.WithoutTenant(ctx, "assignments: list companies to sweep", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.TenantIDs(ctx)
		return err
	})
	if err != nil {
		return err
	}
	var total int64
	for _, t := range tenants {
		err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t), func(ctx context.Context) error {
			auto, err := s.d.Inboxes.AutoAssignInboxIDs(ctx)
			if err != nil || len(auto) == 0 {
				return err
			}
			waiting, err := s.d.Conversations.WaitingByInbox(ctx)
			if err != nil {
				return err
			}
			for _, inbox := range auto {
				if n := waiting[inbox]; n > 0 {
					total += n
					if err := s.d.Enqueuer.AssignInbox(ctx, t, inbox); err != nil {
						return err
					}
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	s.m.queue(ctx, total)
	return nil
}
