package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/sla/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// CheckBatch bounds the cycles one transaction checks.
const CheckBatch = 200

// maxBatches bounds the transactions per company and run, so one company cannot hold the job.
const maxBatches = 10

// Check evaluates, company by company, the cycles that changed or whose deadline came (§6):
// it stores their deadlines, records each missed target once, and lets the conversation's
// history, notices and rules know. It returns how many targets were newly missed.
func (s *Service) Check(ctx context.Context) (int, error) {
	var tenants []uuid.UUID
	err := s.d.Tx.WithoutTenant(ctx, "sla: list companies to check", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.Companies(ctx)
		return err
	})
	if err != nil {
		return 0, err
	}
	total := 0
	var errs []error
	for _, t := range tenants {
		n, err := s.checkTenant(ptenancy.WithTenantID(ctx, t), t)
		total += n
		if err != nil {
			errs = append(errs, err) // the other companies are still checked
		}
	}
	return total, errors.Join(errs...)
}

func (s *Service) checkTenant(ctx context.Context, tenant uuid.UUID) (int, error) {
	total := 0
	for range maxBatches {
		taken := 0
		err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
			rows, err := s.d.Repo.TakeToCheck(ctx, s.d.Clock.Now(), CheckBatch)
			if err != nil {
				return err
			}
			taken = len(rows)
			for _, r := range rows {
				if _, err := s.evaluate(ctx, tenant, r); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return total, err
		}
		total += taken
		if taken < CheckBatch {
			break
		}
	}
	return total, nil
}

// evaluate works out a cycle now, stores the result and records its new misses, in the
// transaction of ctx. It returns the cycle as stored.
func (s *Service) evaluate(ctx context.Context, tenant uuid.UUID, a Applied) (Applied, error) {
	now := s.d.Clock.Now()
	waits, pauses, err := s.d.Repo.Intervals(ctx, []uuid.UUID{a.ID})
	if err != nil {
		return a, err
	}
	facts, err := s.d.Repo.FactsOf(ctx, []uuid.UUID{a.ConversationID})
	if err != nil {
		return a, err
	}
	f := facts[a.ConversationID]
	h, err := s.hours(ctx, a)
	if err != nil {
		return a, err
	}
	res := domain.Evaluate(domain.Input{
		Targets: a.Targets, StartedAt: a.StartedAt, EndedAt: a.EndedAt, EndReason: a.EndReason,
		FirstReplyAt: f.CycleRepliedAt, Waits: waits[a.ID], Pauses: pauses[a.ID], Now: now,
	}, h)
	if err := s.d.Repo.SaveEvaluation(ctx, Evaluation{
		ID: a.ID, FirstResponse: res.FirstResponse, NextResponse: res.NextResponse, Resolution: res.Resolution,
		Outcome: string(res.Outcome), NextCheck: res.NextCheck, Now: now,
	}); err != nil {
		return a, err
	}
	a.FirstResponse, a.NextResponse, a.Resolution, a.Outcome = res.FirstResponse, res.NextResponse, res.Resolution, string(res.Outcome)
	inbox := a.InboxID
	if f.InboxID != uuid.Nil {
		inbox = f.InboxID
	}
	for _, m := range res.Misses {
		fresh, err := s.d.Repo.InsertMiss(ctx, tenant, MissRow{
			AppliedID: a.ID, ConversationID: a.ConversationID, PolicyID: a.PolicyID, InboxID: inbox,
			TeamID: f.TeamID, AssigneeID: f.AssigneeID, Miss: m,
		})
		if err != nil {
			return a, err
		}
		if !fresh {
			continue // recorded by an earlier evaluation
		}
		missMetric(ctx, m.Kind)
		if err := s.timeline(ctx, TimelineEvent{Conversation: a.ConversationID, Kind: EventMissed, Policy: a.PolicyID,
			Reason: string(m.Kind), At: m.MissedAt}); err != nil {
			return a, err
		}
	}
	return a, nil
}

// hours is the clock of a cycle: the inbox's business hours, or the whole day.
func (s *Service) hours(ctx context.Context, a Applied) (domain.Hours, error) {
	if !a.BusinessHours || s.d.Hours == nil {
		return domain.AllDay{}, nil
	}
	add, between, err := s.d.Hours.BusinessClock(ctx, a.InboxID)
	if err != nil {
		return nil, err
	}
	return clockOf{add, between}, nil
}

type clockOf struct {
	add     func(time.Time, float64) (time.Time, bool)
	between func(time.Time, time.Time) float64
}

func (c clockOf) Add(from time.Time, secs float64) (time.Time, bool) { return c.add(from, secs) }
func (c clockOf) Between(from, to time.Time) float64                 { return c.between(from, to) }
