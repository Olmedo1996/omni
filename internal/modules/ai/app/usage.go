package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Summary is what every member needs to know of the AI this month: whether it is available,
// which actions are configured and what was spent against the budget.
type Summary struct {
	Enabled     bool
	Month       string
	SpentE8     int64
	BudgetCents *int64
	// Reached: the budget of the month is used up.
	Reached  bool
	Features map[domain.Feature]bool
	// DailyCap is the person's daily cap (0 = none) and UsedToday their calls today.
	DailyCap  int32
	UsedToday int64
}

// UsageSummary returns the summary of the company of the person, for the person.
func (s *Service) UsageSummary(ctx context.Context) (Summary, error) {
	a, err := s.d.Auth.Member(ctx)
	if err != nil {
		return Summary{}, err
	}
	var out Summary
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		st, err := s.d.Repo.Settings(ctx, a.TenantID)
		if err != nil {
			return err
		}
		loc, err := s.d.Tenants.TimeZoneTx(ctx, a.TenantID)
		if err != nil {
			return err
		}
		now := s.d.Clock.Now()
		month, start := domain.Month(now, loc)
		spent, err := s.d.Repo.SpentSince(ctx, start)
		if err != nil {
			return err
		}
		used, err := s.d.Repo.CallsSince(ctx, a.UserID, domain.DayStart(now, loc))
		if err != nil {
			return err
		}
		out = Summary{
			Enabled: st.Enabled, Month: month, SpentE8: spent, BudgetCents: st.BudgetCents,
			Features: map[domain.Feature]bool{}, DailyCap: st.DailyCallsPerUser, UsedToday: used,
		}
		out.Reached = st.BudgetCents != nil && spent >= *st.BudgetCents*1_000_000
		for _, f := range domain.Features {
			_, ok := st.Models[f]
			out.Features[f] = ok
		}
		out.Features[domain.FeatureCopilot] = out.Features[domain.FeatureCopilot] || out.Features[domain.FeatureReply]
		return nil
	})
	return out, err
}

// UsageReport is the usage of one month, grouped.
type UsageReport struct {
	Month  string
	Group  string
	Groups []UsageGroup
	Total  UsageGroup
}

// Usage returns the usage of a month (YYYY-MM in the company's time zone; "" = this month)
// grouped by provider, model, feature or person.
func (s *Service) Usage(ctx context.Context, month, group string) (UsageReport, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return UsageReport{}, err
	}
	switch group {
	case GroupProvider, GroupModel, GroupFeature, GroupUser:
	case "":
		group = GroupProvider
	default:
		return UsageReport{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "group", Code: "invalid"}}}
	}
	var out UsageReport
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		loc, err := s.d.Tenants.TimeZoneTx(ctx, a.TenantID)
		if err != nil {
			return err
		}
		var start time.Time
		if month == "" {
			month, start = domain.Month(s.d.Clock.Now(), loc)
		} else {
			t, err := time.ParseInLocation("2006-01", month, loc)
			if err != nil || t.Year() < 2000 || t.Year() > 2100 {
				return &domain.ValidationError{Fields: []domain.FieldError{{Field: "month", Code: "invalid"}}}
			}
			start = t
		}
		groups, err := s.d.Repo.UsageByGroup(ctx, group, start, start.AddDate(0, 1, 0))
		if err != nil {
			return err
		}
		out = UsageReport{Month: month, Group: group, Groups: groups}
		for _, g := range groups {
			out.Total.Calls += g.Calls
			out.Total.Failed += g.Failed
			out.Total.InputTokens += g.InputTokens
			out.Total.OutputTokens += g.OutputTokens
			out.Total.CostE8 += g.CostE8
			out.Total.Estimated += g.Estimated
		}
		return nil
	})
	return out, err
}

// Retention is how long usage is kept: 13 months, so a year can be compared.
const Retention = 13 * 31 * 24 * time.Hour

// PurgeBatch bounds one purge pass of a company.
const PurgeBatch = 5000

// PurgeUsage deletes the usage older than the retention of every company and returns how
// many rows (the daily job calls it).
func (s *Service) PurgeUsage(ctx context.Context) (int64, error) {
	var tenants []uuid.UUID
	if err := s.d.Tx.WithoutTenant(ctx, "ai: list companies to purge usage", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.TenantIDs(ctx)
		return err
	}); err != nil {
		return 0, err
	}
	before := s.d.Clock.Now().Add(-Retention)
	var total int64
	for _, t := range tenants {
		for {
			var n int64
			err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t), func(ctx context.Context) error {
				var err error
				n, err = s.d.Repo.PurgeUsage(ctx, before, PurgeBatch)
				return err
			})
			total += n
			if err != nil {
				return total, err
			}
			if n < PurgeBatch {
				break
			}
		}
	}
	return total, nil
}
