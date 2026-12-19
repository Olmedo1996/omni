package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/sla/domain"
)

// ReportLimit bounds the misses the report lists.
const ReportLimit = 500

// MaxReportDays bounds the range of the report, like the other reports (spec 0033).
const MaxReportDays = 366

// ReportQuery is a range of days of the company and optional filters.
type ReportQuery struct {
	From, To                   string // YYYY-MM-DD, both included
	Policy, Inbox, Team, Agent *uuid.UUID
}

// Report is the SLA tab (§9): cycles started in the range, how many ended hit or missed (the
// ones still running count in neither, §5.8), the misses of the range and their list.
type Report struct {
	From, To string
	TimeZone string
	Totals   ReportTotals
	Misses   []ReportMiss
}

// Report reads the SLA tab of reports (reports.read).
func (s *Service) Report(ctx context.Context, q ReportQuery) (Report, error) {
	a, err := s.d.Auth.Reports(ctx)
	if err != nil {
		return Report{}, err
	}
	var out Report
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		zone, err := s.d.Repo.CompanyTimeZone(ctx, a.TenantID)
		if err != nil {
			return err
		}
		loc, err := time.LoadLocation(zone)
		if err != nil {
			loc = time.UTC
		}
		from, errF := time.ParseInLocation(time.DateOnly, q.From, loc)
		to, errT := time.ParseInLocation(time.DateOnly, q.To, loc)
		var fields []domain.FieldError
		if errF != nil {
			fields = append(fields, domain.FieldError{Field: "from", Code: "invalid"})
		}
		if errT != nil {
			fields = append(fields, domain.FieldError{Field: "to", Code: "invalid"})
		}
		if errF == nil && errT == nil && (to.Before(from) || to.Sub(from) > (MaxReportDays-1)*24*time.Hour+time.Hour) {
			fields = append(fields, domain.FieldError{Field: "to", Code: "invalid_range"})
		}
		if len(fields) > 0 {
			return &domain.ValidationError{Fields: fields}
		}
		until := time.Date(to.Year(), to.Month(), to.Day()+1, 0, 0, 0, 0, loc)
		f := ReportFilter{From: from, Until: until, Policy: q.Policy, Inbox: q.Inbox, Team: q.Team, Agent: q.Agent}
		totals, err := s.d.Repo.ReportTotals(ctx, f)
		if err != nil {
			return err
		}
		misses, err := s.d.Repo.ReportMisses(ctx, f, ReportLimit)
		if err != nil {
			return err
		}
		out = Report{From: q.From, To: q.To, TimeZone: loc.String(), Totals: totals, Misses: misses}
		return nil
	})
	return out, err
}
