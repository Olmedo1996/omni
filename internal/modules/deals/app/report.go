package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/deals/domain"
)

// The report of a pipeline (spec 0073): the funnel of the deals created in the period, what was
// won and lost, why deals were lost and what each owner won and has open.

// ReportData is what the report reads from the database, for the period since a time.
type ReportData struct {
	// Reached: of the deals created in the period, how many reached each open stage.
	Reached     map[uuid.UUID]int64
	Created     int64
	Won, Lost   int64
	WonAmount   int64
	LostAmount  int64
	WonDays     float64
	LostReasons []LostReason
	Owners      []OwnerTotal
}

// LostReason is why deals were lost, and how many; an empty reason is a deal lost without one.
type LostReason struct {
	Reason string
	Count  int64
}

// OwnerTotal is what one owner won in the period and has open now; OwnerID nil is no owner.
type OwnerTotal struct {
	OwnerID    *uuid.UUID
	Won        int64
	WonAmount  int64
	Open       int64
	OpenAmount int64
}

// ReportStage is an open stage of the funnel: how many deals of the period reached it, and
// what it holds now.
type ReportStage struct {
	Stage      domain.Stage
	Reached    int64
	OpenCount  int64
	OpenAmount int64
}

// Report is the report of a pipeline for the last Days days.
type Report struct {
	Pipeline domain.Pipeline
	Days     int
	Stages   []ReportStage
	ReportData
}

// WinRate is the share of the deals closed in the period that were won, 0 to 100; nil with none closed.
func (r Report) WinRate() *int {
	closed := r.Won + r.Lost
	if closed == 0 {
		return nil
	}
	rate := int((r.Won*100 + closed/2) / closed)
	return &rate
}


// Report reads the report of a pipeline for the last days days. Permission deals.read.
func (s *Service) Report(ctx context.Context, pipeline uuid.UUID, days int) (Report, error) {
	if _, err := s.d.Auth.Read(ctx); err != nil {
		return Report{}, err
	}
	switch days {
	case 7, 30, 90, 365:
	default:
		return Report{}, invalid("days", "invalid")
	}
	now := s.now()
	since := now.Add(-time.Duration(days) * 24 * time.Hour)
	out := Report{Days: days}
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		p, err := s.d.Repo.Pipeline(ctx, pipeline, false)
		if err != nil {
			return err
		}
		data, err := s.d.Repo.Report(ctx, pipeline, since)
		if err != nil {
			return err
		}
		// Only what is open now: a closed stage counts nothing closed after the future.
		totals, err := s.d.Repo.Totals(ctx, pipeline, Filter{ClosedSince: now.Add(time.Hour)})
		if err != nil {
			return err
		}
		open := map[uuid.UUID]StageTotal{}
		for _, t := range totals {
			open[t.StageID] = t
		}
		out.Pipeline, out.ReportData = p, data
		for _, st := range p.Stages {
			if st.Kind != domain.KindOpen {
				continue
			}
			t := open[st.ID]
			out.Stages = append(out.Stages, ReportStage{Stage: st, Reached: data.Reached[st.ID], OpenCount: t.Count, OpenAmount: t.Amount})
		}
		return nil
	})
	return out, err
}
