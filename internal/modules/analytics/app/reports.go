package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/analytics/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Query is what a report of a range asks: the days, at most one filter and whether times
// count only the business hours.
type Query struct {
	From, To string
	Filter   domain.Filter
	Business bool
}

// Card is one metric of a range: how many facts and, for times, their average and median
// in seconds (nil without facts).
type Card struct {
	Metric          domain.Metric
	Count           int64
	Average, Median *float64
}

// Summary is the cards of a range and of the range before it (§5.4).
type Summary struct {
	Range, PreviousRange domain.Range
	Current, Previous    []Card
	UpdatedAt            *time.Time
	TimeZone             string
}

// Point is one bucket of a series.
type Point struct {
	Start   time.Time
	Count   int64
	Average *float64
}

// Series is a metric of a range, bucket by bucket.
type Series struct {
	Range  domain.Range
	Metric domain.Metric
	Group  string
	Points []Point
}

// Row is one agent, team or inbox of a table.
type Row struct {
	ID    uuid.UUID
	Name  string
	Gone  bool
	Cards []Card
}

// Table is the rows of a range for one dimension.
type Table struct {
	Range    domain.Range
	TimeZone string
	Rows     []Row
}

// begin authorises with auth and spends one event of the person's rate limit.
func (s *Service) begin(ctx context.Context, auth func(context.Context) (Actor, error)) (Actor, error) {
	a, err := auth(ctx)
	if err != nil {
		return Actor{}, err
	}
	if s.d.Limiter != nil {
		if ok, retry := s.d.Limiter.Allow(ctx, PolicyReports, a.UserID.String()); !ok {
			return Actor{}, &domain.RateLimitedError{RetryAfter: retry}
		}
	}
	return a, nil
}

// read runs fn in a transaction of the person's company with the time limit set, the
// company's time zone and its today.
func (s *Service) read(ctx context.Context, a Actor, report string, fn func(ctx context.Context, loc *time.Location, today time.Time) error) error {
	start := time.Now()
	err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, a.TenantID), func(ctx context.Context) error {
		if err := s.d.Repo.SetTimeout(ctx, s.d.Timeout); err != nil {
			return err
		}
		zone, err := s.d.Repo.TimeZone(ctx, a.TenantID)
		if err != nil {
			return err
		}
		loc, err := time.LoadLocation(zone)
		if err != nil {
			loc = time.UTC
		}
		return fn(ctx, loc, domain.Date(s.d.Clock.Now(), loc))
	})
	record(ctx, report, err, time.Since(start))
	return err
}

// Live counts the conversations now, narrowed to a team or an inbox.
func (s *Service) Live(ctx context.Context, team, inbox *uuid.UUID) (Live, error) {
	a, err := s.begin(ctx, s.d.Auth.Reports)
	if err != nil {
		return Live{}, err
	}
	var out Live
	err = s.read(ctx, a, "live", func(ctx context.Context, _ *time.Location, _ time.Time) error {
		out, err = s.d.Repo.Live(ctx, a.TenantID, team, inbox)
		return err
	})
	return out, err
}

// LiveAgents lists each member with its presence and open conversations now.
func (s *Service) LiveAgents(ctx context.Context, team, inbox *uuid.UUID) ([]LiveAgent, error) {
	a, err := s.begin(ctx, s.d.Auth.Reports)
	if err != nil {
		return nil, err
	}
	var out []LiveAgent
	err = s.read(ctx, a, "live_agents", func(ctx context.Context, _ *time.Location, _ time.Time) error {
		out, err = s.d.Repo.LiveAgents(ctx, a.TenantID, team, inbox, s.d.Clock.Now().Add(-PresenceWindow))
		return err
	})
	return out, err
}

// LiveTeams lists each team with its open conversations now.
func (s *Service) LiveTeams(ctx context.Context, inbox *uuid.UUID) ([]LiveTeam, error) {
	a, err := s.begin(ctx, s.d.Auth.Reports)
	if err != nil {
		return nil, err
	}
	var out []LiveTeam
	err = s.read(ctx, a, "live_teams", func(ctx context.Context, _ *time.Location, _ time.Time) error {
		out, err = s.d.Repo.LiveTeams(ctx, a.TenantID, inbox)
		return err
	})
	return out, err
}

// Summary is the cards of a range and the one before it.
func (s *Service) Summary(ctx context.Context, q Query) (Summary, error) {
	a, err := s.begin(ctx, s.d.Auth.Reports)
	if err != nil {
		return Summary{}, err
	}
	return s.summary(ctx, a, "summary", q)
}

// Me is the summary of the person who asks, whatever their role (§3).
func (s *Service) Me(ctx context.Context, from, to string, business bool) (Summary, error) {
	a, err := s.begin(ctx, s.d.Auth.Member)
	if err != nil {
		return Summary{}, err
	}
	me := a.UserID
	return s.summary(ctx, a, "me", Query{From: from, To: to, Business: business, Filter: domain.Filter{Agent: &me}})
}

func (s *Service) summary(ctx context.Context, a Actor, report string, q Query) (Summary, error) {
	var out Summary
	err := s.read(ctx, a, report, func(ctx context.Context, loc *time.Location, today time.Time) error {
		r, err := domain.ParseRange(q.From, q.To, today)
		if err != nil {
			return err
		}
		cur, err := s.d.Repo.Totals(ctx, a.TenantID, q.Filter, r)
		if err != nil {
			return err
		}
		prevRange := r.Previous()
		prev, err := s.d.Repo.Totals(ctx, a.TenantID, q.Filter, prevRange)
		if err != nil {
			return err
		}
		since, until := r.Instants(loc)
		med, err := s.d.Repo.Medians(ctx, a.TenantID, q.Filter, since, until)
		if err != nil {
			return err
		}
		updated, err := s.d.Repo.LastComputed(ctx, a.TenantID, r)
		if err != nil {
			return err
		}
		out = Summary{
			Range: r, PreviousRange: prevRange, TimeZone: loc.String(), UpdatedAt: updated,
			Current: cards(cur, med, q.Business), Previous: cards(prev, nil, q.Business),
		}
		return nil
	})
	return out, err
}

// cards turns the sums of a range into the cards of every metric.
func cards(sums map[string]domain.Sums, med Medians, business bool) []Card {
	out := make([]Card, 0, len(domain.Metrics))
	for _, m := range domain.Metrics {
		sm := sums[m.Fact]
		c := Card{Metric: m, Count: sm.Count}
		if m.Time {
			c.Average = sm.Average(business)
			if v, ok := med[m.Fact]; ok && sm.Count > 0 {
				x := v.All
				if business {
					x = v.Business
				}
				c.Median = &x
			}
		}
		out = append(out, c)
	}
	return out
}

// Series is one metric of a range by day, week or month ("" picks one for the range).
func (s *Service) Series(ctx context.Context, q Query, metric, group string) (Series, error) {
	a, err := s.begin(ctx, s.d.Auth.Reports)
	if err != nil {
		return Series{}, err
	}
	m, ok := domain.MetricByName(metric)
	if !ok {
		return Series{}, &domain.FieldError{Code: "invalid_filter", Field: "metric"}
	}
	var out Series
	err = s.read(ctx, a, "series", func(ctx context.Context, _ *time.Location, today time.Time) error {
		r, err := domain.ParseRange(q.From, q.To, today)
		if err != nil {
			return err
		}
		g := group
		if g == "" {
			g = domain.DefaultGroup(r)
		}
		if !domain.GroupAllowed(g, r) {
			return &domain.FieldError{Code: "invalid_range", Field: "group_by"}
		}
		days, err := s.d.Repo.Series(ctx, a.TenantID, q.Filter, m.Fact, r)
		if err != nil {
			return err
		}
		buckets := map[time.Time]domain.Sums{}
		for d, sm := range days {
			b := domain.BucketOf(g, d, r)
			buckets[b] = buckets[b].Add(sm)
		}
		out = Series{Range: r, Metric: m, Group: g}
		for _, b := range domain.Buckets(g, r) {
			sm := buckets[b]
			p := Point{Start: b, Count: sm.Count}
			if m.Time {
				p.Average = sm.Average(q.Business)
			}
			out.Points = append(out.Points, p)
		}
		return nil
	})
	return out, err
}

// Table lists the agents, teams or inboxes with facts in the range.
func (s *Service) Table(ctx context.Context, dimension string, q Query) (Table, error) {
	a, err := s.begin(ctx, s.d.Auth.Reports)
	if err != nil {
		return Table{}, err
	}
	switch dimension {
	case domain.DimensionUser, domain.DimensionTeam, domain.DimensionBox:
	default:
		return Table{}, &domain.FieldError{Code: "invalid_filter", Field: "dimension"}
	}
	var out Table
	err = s.read(ctx, a, "table_"+dimension, func(ctx context.Context, loc *time.Location, today time.Time) error {
		r, err := domain.ParseRange(q.From, q.To, today)
		if err != nil {
			return err
		}
		rows, err := s.d.Repo.Table(ctx, a.TenantID, dimension, r)
		if err != nil {
			return err
		}
		ids := make([]uuid.UUID, 0, len(rows))
		for id := range rows {
			ids = append(ids, id)
		}
		names, err := s.d.Repo.Names(ctx, a.TenantID, dimension, ids)
		if err != nil {
			return err
		}
		out = Table{Range: r, TimeZone: loc.String()}
		for _, id := range ids {
			n := names[id]
			out.Rows = append(out.Rows, Row{ID: id, Name: n.Name, Gone: n.Gone || n.Name == "", Cards: cards(rows[id], nil, q.Business)})
		}
		sortRows(out.Rows)
		return nil
	})
	return out, err
}
