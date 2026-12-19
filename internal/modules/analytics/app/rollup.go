package app

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// sortRows orders a table by name, the gone ones last.
func sortRows(rows []Row) {
	slices.SortFunc(rows, func(a, b Row) int {
		if a.Gone != b.Gone {
			if a.Gone {
				return 1
			}
			return -1
		}
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ID.String(), b.ID.String()))
	})
}

// RollupBatch bounds the facts one transaction rolls up.
const RollupBatch = 2000

// maxBatches bounds the transactions per company and run, so one company cannot hold the job.
const maxBatches = 20

// Rollup recomputes, company by company, the days that have facts not rolled up yet (§6). It
// returns how many facts it rolled up. Two runs at once take different facts and wait for each
// other on the days they share, so they give the same aggregates.
func (s *Service) Rollup(ctx context.Context) (int, error) {
	var tenants []uuid.UUID
	err := s.d.Tx.WithoutTenant(ctx, "analytics: list companies to roll up", func(ctx context.Context) error {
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
		n, err := s.rollupTenant(ptenancy.WithTenantID(ctx, t), t)
		total += n
		if err != nil {
			errs = append(errs, err) // the other companies still roll up
		}
	}
	return total, errors.Join(errs...)
}

func (s *Service) rollupTenant(ctx context.Context, tenant uuid.UUID) (int, error) {
	start := time.Now()
	defer func() { rollupDuration.Record(ctx, time.Since(start).Seconds()) }()
	total := 0
	for range maxBatches {
		n := 0
		err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
			facts, err := s.d.Repo.LockPendingFacts(ctx, tenant, RollupBatch)
			if err != nil || len(facts) == 0 {
				return err
			}
			n = len(facts)
			now := s.d.Clock.Now()
			oldest := facts[0].OccurredAt
			var biz []Business
			hours := map[uuid.UUID]func(from, to time.Time) float64{}
			days := map[time.Time]bool{}
			for _, f := range facts {
				days[f.Day] = true
				if f.OccurredAt.Before(oldest) {
					oldest = f.OccurredAt
				}
				if f.Seconds == nil || f.StartedAt == nil {
					continue
				}
				fn, ok := hours[f.InboxID]
				if !ok {
					fn = func(from, to time.Time) float64 { return to.Sub(from).Seconds() }
					if s.d.Hours != nil {
						if fn, err = s.d.Hours.WorkingTime(ctx, f.InboxID); err != nil {
							return err
						}
					}
					hours[f.InboxID] = fn
				}
				biz = append(biz, Business{Kind: f.Kind, SourceID: f.SourceID, Seconds: max(fn(*f.StartedAt, f.OccurredAt), 0)})
			}
			if err := s.d.Repo.SetBusinessSeconds(ctx, tenant, biz); err != nil {
				return err
			}
			list := make([]time.Time, 0, len(days))
			for d := range days {
				list = append(list, d)
			}
			slices.SortFunc(list, func(a, b time.Time) int { return a.Compare(b) })
			if err := s.d.Repo.Recompute(ctx, tenant, list, facts, now); err != nil {
				return err
			}
			rollupLag.Record(ctx, now.Sub(oldest).Seconds())
			return nil
		})
		if err != nil {
			return total, err
		}
		total += n
		if n < RollupBatch {
			break
		}
	}
	return total, nil
}
