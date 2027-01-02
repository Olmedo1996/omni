// Package postgres implements the reports persistence port with sqlc. Every method runs in
// the transaction of the context (tx.From), whose company comes from the context, so row
// level security applies on top of the company each query names.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Olmedo1996/omni/internal/modules/analytics/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/analytics/app"
	"github.com/Olmedo1996/omni/internal/modules/analytics/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// guard is how long past the statement timeout the context waits before it gives up on a
// database that does not answer at all.
const guard = 2 * time.Second

// writeTimeout bounds the queries of the rollup.
const writeTimeout = 30 * time.Second

// Repo is the reports repository.
type Repo struct {
	// Timeout is the statement timeout of a report (SetTimeout); it also bounds the context
	// of every query, with a guard.
	Timeout time.Duration
}

var _ app.Repository = Repo{}

func run[T any](ctx context.Context, d time.Duration, what string, fn func(ctx context.Context, q *sqlcgen.Queries) (T, error)) (T, error) {
	var zero T
	t, err := tx.From(ctx)
	if err != nil {
		return zero, err
	}
	ctx, cancel := context.WithTimeout(ctx, d+guard)
	defer cancel()
	v, err := fn(ctx, sqlcgen.New(t))
	switch {
	case err == nil:
		return v, nil
	case isTimeout(err):
		return zero, domain.ErrTimeout
	}
	return zero, fmt.Errorf("reports: %s: %w", what, err)
}

func (r Repo) read(ctx context.Context, what string, fn func(ctx context.Context, q *sqlcgen.Queries) error) error {
	_, err := run(ctx, r.Timeout, what, func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, fn(ctx, q)
	})
	return err
}

func write(ctx context.Context, what string, fn func(ctx context.Context, q *sqlcgen.Queries) error) error {
	_, err := run(ctx, writeTimeout, what, func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, fn(ctx, q)
	})
	return err
}

// isTimeout tells the statement timeout (57014, query_canceled) or the context deadline.
func isTimeout(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "57014" || errors.Is(err, context.DeadlineExceeded)
}

// SetTimeout bounds every query of the transaction.
func (r Repo) SetTimeout(ctx context.Context, d time.Duration) error {
	return r.read(ctx, "set timeout", func(ctx context.Context, q *sqlcgen.Queries) error {
		return q.SetReportTimeout(ctx, strconv.FormatInt(d.Milliseconds(), 10))
	})
}

// TimeZone is the company's time zone.
func (r Repo) TimeZone(ctx context.Context, tenant uuid.UUID) (string, error) {
	return run(ctx, r.Timeout, "time zone", func(ctx context.Context, q *sqlcgen.Queries) (string, error) {
		return q.CompanyTimeZone(ctx, tenant)
	})
}

// Live counts the conversations now.
func (r Repo) Live(ctx context.Context, tenant uuid.UUID, team, inbox *uuid.UUID) (app.Live, error) {
	return run(ctx, r.Timeout, "live", func(ctx context.Context, q *sqlcgen.Queries) (app.Live, error) {
		row, err := q.Live(ctx, sqlcgen.LiveParams{TenantID: tenant, TeamID: team, InboxID: inbox})
		return app.Live{Open: row.Open, Unattended: row.Unattended, Unassigned: row.Unassigned, Pending: row.Pending, Snoozed: row.Snoozed}, err
	})
}

// AssistantOutcomes counts the attentions of the AI assistant of a range by how they ended.
func (r Repo) AssistantOutcomes(ctx context.Context, tenant uuid.UUID, team, inbox *uuid.UUID, since, until time.Time) ([]app.AssistantOutcome, error) {
	return run(ctx, r.Timeout, "assistant", func(ctx context.Context, q *sqlcgen.Queries) ([]app.AssistantOutcome, error) {
		rows, err := q.AssistantOutcomes(ctx, sqlcgen.AssistantOutcomesParams{TenantID: tenant, Since: since, Until: until, TeamID: team, InboxID: inbox})
		out := make([]app.AssistantOutcome, 0, len(rows))
		for _, x := range rows {
			out = append(out, app.AssistantOutcome{End: x.EndKind, Reason: x.Reason, Count: x.Count})
		}
		return out, err
	})
}

// ToneRows reads the conversations of a range by their tone.
func (r Repo) ToneRows(ctx context.Context, tenant uuid.UUID, team, inbox *uuid.UUID, since, until time.Time) ([]app.ToneRow, error) {
	return run(ctx, r.Timeout, "tone", func(ctx context.Context, q *sqlcgen.Queries) ([]app.ToneRow, error) {
		rows, err := q.ToneByConversation(ctx, sqlcgen.ToneByConversationParams{TenantID: tenant, Since: since, Until: until, TeamID: team, InboxID: inbox})
		out := make([]app.ToneRow, 0, len(rows))
		for _, x := range rows {
			out = append(out, app.ToneRow{Tone: x.Tone, Urgent: x.ToneUrgent, Conversations: x.Conversations, Resolved: x.Resolved,
				Replied: x.Replied, ReplySeconds: x.ReplySeconds})
		}
		return out, err
	})
}

// TonePriorityRaises counts the priorities the AI raised for the tone in a range.
func (r Repo) TonePriorityRaises(ctx context.Context, tenant uuid.UUID, team, inbox *uuid.UUID, since, until time.Time) (int64, error) {
	return run(ctx, r.Timeout, "tone raises", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.TonePriorityRaises(ctx, sqlcgen.TonePriorityRaisesParams{TenantID: tenant, Since: since, Until: until, TeamID: team, InboxID: inbox})
	})
}

// LiveAgents lists the members now.
func (r Repo) LiveAgents(ctx context.Context, tenant uuid.UUID, team, inbox *uuid.UUID, staleBefore time.Time) ([]app.LiveAgent, error) {
	return run(ctx, r.Timeout, "live agents", func(ctx context.Context, q *sqlcgen.Queries) ([]app.LiveAgent, error) {
		rows, err := q.LiveAgents(ctx, sqlcgen.LiveAgentsParams{TenantID: tenant, TeamID: team, InboxID: inbox, StaleBefore: staleBefore})
		out := make([]app.LiveAgent, 0, len(rows))
		for _, x := range rows {
			out = append(out, app.LiveAgent{UserID: x.UserID, Name: x.DisplayName, Presence: x.Presence, Open: x.Open, Unattended: x.Unattended})
		}
		return out, err
	})
}

// LiveTeams lists the teams now.
func (r Repo) LiveTeams(ctx context.Context, tenant uuid.UUID, inbox *uuid.UUID) ([]app.LiveTeam, error) {
	return run(ctx, r.Timeout, "live teams", func(ctx context.Context, q *sqlcgen.Queries) ([]app.LiveTeam, error) {
		rows, err := q.LiveTeams(ctx, sqlcgen.LiveTeamsParams{TenantID: tenant, InboxID: inbox})
		out := make([]app.LiveTeam, 0, len(rows))
		for _, x := range rows {
			out = append(out, app.LiveTeam{ID: x.ID, Name: x.Name, Open: x.Open, Unattended: x.Unattended, Unassigned: x.Unassigned})
		}
		return out, err
	})
}

func sums(count int64, sec, biz float64) domain.Sums {
	return domain.Sums{Count: count, Seconds: sec, BizSeconds: biz}
}

// Totals sums a range: from the daily aggregates for no filter or one, from the facts for more.
func (r Repo) Totals(ctx context.Context, tenant uuid.UUID, f domain.Filter, rg domain.Range) (map[string]domain.Sums, error) {
	return run(ctx, r.Timeout, "totals", func(ctx context.Context, q *sqlcgen.Queries) (map[string]domain.Sums, error) {
		out := map[string]domain.Sums{}
		if f.Count() > 1 {
			rows, err := q.RawTotals(ctx, sqlcgen.RawTotalsParams{TenantID: tenant, Since: rg.From, Until: rg.To, AgentID: f.Agent, TeamID: f.Team, InboxID: f.Inbox})
			for _, x := range rows {
				out[x.Metric] = sums(x.Count, x.SumSeconds, x.SumBusinessSeconds)
			}
			return out, err
		}
		dimension, id := f.Dimension()
		rows, err := q.Totals(ctx, sqlcgen.TotalsParams{TenantID: tenant, Dimension: dimension, DimensionID: id, Since: rg.From, Until: rg.To})
		for _, x := range rows {
			out[x.Metric] = sums(x.Count, x.SumSeconds, x.SumBusinessSeconds)
		}
		return out, err
	})
}

func day(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }

// Series reads the days of one metric, like Totals.
func (r Repo) Series(ctx context.Context, tenant uuid.UUID, f domain.Filter, fact string, rg domain.Range) (map[time.Time]domain.Sums, error) {
	return run(ctx, r.Timeout, "series", func(ctx context.Context, q *sqlcgen.Queries) (map[time.Time]domain.Sums, error) {
		out := map[time.Time]domain.Sums{}
		if f.Count() > 1 {
			rows, err := q.RawSeries(ctx, sqlcgen.RawSeriesParams{TenantID: tenant, Kind: fact, Since: rg.From, Until: rg.To, AgentID: f.Agent, TeamID: f.Team, InboxID: f.Inbox})
			for _, x := range rows {
				out[day(x.Day)] = sums(x.Count, x.SumSeconds, x.SumBusinessSeconds)
			}
			return out, err
		}
		dimension, id := f.Dimension()
		rows, err := q.Series(ctx, sqlcgen.SeriesParams{TenantID: tenant, Dimension: dimension, DimensionID: id, Metric: fact, Since: rg.From, Until: rg.To})
		for _, x := range rows {
			out[day(x.Day)] = sums(x.Count, x.SumSeconds, x.SumBusinessSeconds)
		}
		return out, err
	})
}

// Table sums a range per agent, team or inbox.
func (r Repo) Table(ctx context.Context, tenant uuid.UUID, dimension string, rg domain.Range) (map[uuid.UUID]map[string]domain.Sums, error) {
	return run(ctx, r.Timeout, "table", func(ctx context.Context, q *sqlcgen.Queries) (map[uuid.UUID]map[string]domain.Sums, error) {
		rows, err := q.Table(ctx, sqlcgen.TableParams{TenantID: tenant, Dimension: dimension, Since: rg.From, Until: rg.To})
		out := map[uuid.UUID]map[string]domain.Sums{}
		for _, x := range rows {
			if out[x.DimensionID] == nil {
				out[x.DimensionID] = map[string]domain.Sums{}
			}
			out[x.DimensionID][x.Metric] = sums(x.Count, x.SumSeconds, x.SumBusinessSeconds)
		}
		return out, err
	})
}

// Medians reads the medians of the time metrics from the facts.
func (r Repo) Medians(ctx context.Context, tenant uuid.UUID, f domain.Filter, since, until time.Time) (app.Medians, error) {
	return run(ctx, r.Timeout, "medians", func(ctx context.Context, q *sqlcgen.Queries) (app.Medians, error) {
		rows, err := q.Medians(ctx, sqlcgen.MediansParams{TenantID: tenant, Since: since, Until: until, AgentID: f.Agent, TeamID: f.Team, InboxID: f.Inbox})
		out := app.Medians{}
		for _, x := range rows {
			out[x.Kind] = struct{ All, Business float64 }{x.Median, x.MedianBusiness}
		}
		return out, err
	})
}

// LastComputed is when the days of the range were last recomputed (nil: never).
func (r Repo) LastComputed(ctx context.Context, tenant uuid.UUID, rg domain.Range) (*time.Time, error) {
	return run(ctx, r.Timeout, "last computed", func(ctx context.Context, q *sqlcgen.Queries) (*time.Time, error) {
		t, err := q.LastComputed(ctx, sqlcgen.LastComputedParams{TenantID: tenant, Since: rg.From, Until: rg.To})
		if err != nil || t.Unix() == 0 {
			return nil, err
		}
		return &t, nil
	})
}

// Names finds the names of the agents, teams or inboxes of a table.
func (r Repo) Names(ctx context.Context, tenant uuid.UUID, dimension string, ids []uuid.UUID) (map[uuid.UUID]app.Named, error) {
	return run(ctx, r.Timeout, "names", func(ctx context.Context, q *sqlcgen.Queries) (map[uuid.UUID]app.Named, error) {
		out := make(map[uuid.UUID]app.Named, len(ids))
		if len(ids) == 0 {
			return out, nil
		}
		switch dimension {
		case domain.DimensionUser:
			rows, err := q.AgentNames(ctx, sqlcgen.AgentNamesParams{TenantID: tenant, Ids: ids})
			for _, x := range rows {
				out[x.ID] = app.Named{Name: x.DisplayName, Gone: !x.Member}
			}
			return out, err
		case domain.DimensionTeam:
			rows, err := q.TeamNames(ctx, sqlcgen.TeamNamesParams{TenantID: tenant, Ids: ids})
			for _, x := range rows {
				out[x.ID] = app.Named{Name: x.Name}
			}
			return out, err
		default:
			rows, err := q.InboxNames(ctx, sqlcgen.InboxNamesParams{TenantID: tenant, Ids: ids})
			for _, x := range rows {
				out[x.ID] = app.Named{Name: x.Name, Gone: x.Archived}
			}
			return out, err
		}
	})
}

// Companies lists every company, without a company (tenants is global).
func (Repo) Companies(ctx context.Context) ([]uuid.UUID, error) {
	return run(ctx, writeTimeout, "companies", func(ctx context.Context, q *sqlcgen.Queries) ([]uuid.UUID, error) {
		return q.Companies(ctx)
	})
}

// LockPendingFacts takes the facts not rolled up yet.
func (Repo) LockPendingFacts(ctx context.Context, tenant uuid.UUID, limit int) ([]app.Fact, error) {
	return run(ctx, writeTimeout, "pending facts", func(ctx context.Context, q *sqlcgen.Queries) ([]app.Fact, error) {
		rows, err := q.LockPendingFacts(ctx, sqlcgen.LockPendingFactsParams{TenantID: tenant, Lim: int32(min(max(limit, 1), 10000))}) //nolint:gosec // bounded above
		out := make([]app.Fact, 0, len(rows))
		for _, x := range rows {
			out = append(out, app.Fact{
				Kind: x.Kind, SourceID: x.SourceID, Day: day(x.Day),
				InboxID: x.InboxID, StartedAt: x.StartedAt, OccurredAt: x.OccurredAt, Seconds: x.Seconds,
			})
		}
		return out, err
	})
}

// SetBusinessSeconds writes the business seconds of facts.
func (Repo) SetBusinessSeconds(ctx context.Context, tenant uuid.UUID, b []app.Business) error {
	if len(b) == 0 {
		return nil
	}
	p := sqlcgen.SetBusinessSecondsParams{TenantID: tenant}
	for _, x := range b {
		p.Kinds = append(p.Kinds, x.Kind)
		p.SourceIds = append(p.SourceIds, x.SourceID)
		p.Business = append(p.Business, x.Seconds)
	}
	return write(ctx, "business seconds", func(ctx context.Context, q *sqlcgen.Queries) error {
		return q.SetBusinessSeconds(ctx, p)
	})
}

// Recompute locks the days, rebuilds their aggregates and marks the facts rolled up.
func (Repo) Recompute(ctx context.Context, tenant uuid.UUID, days []time.Time, rolled []app.Fact, now time.Time) error {
	return write(ctx, "recompute", func(ctx context.Context, q *sqlcgen.Queries) error {
		if err := q.EnsureDays(ctx, sqlcgen.EnsureDaysParams{TenantID: tenant, Days: days}); err != nil {
			return err
		}
		if _, err := q.LockDays(ctx, sqlcgen.LockDaysParams{TenantID: tenant, Days: days}); err != nil {
			return err
		}
		if err := q.DeleteDaily(ctx, sqlcgen.DeleteDailyParams{TenantID: tenant, Days: days}); err != nil {
			return err
		}
		if err := q.InsertDaily(ctx, sqlcgen.InsertDailyParams{TenantID: tenant, Days: days}); err != nil {
			return err
		}
		m := sqlcgen.MarkRolledParams{TenantID: tenant}
		for _, f := range rolled {
			m.Kinds = append(m.Kinds, f.Kind)
			m.SourceIds = append(m.SourceIds, f.SourceID)
		}
		if err := q.MarkRolled(ctx, m); err != nil {
			return err
		}
		return q.TouchDays(ctx, sqlcgen.TouchDaysParams{TenantID: tenant, Days: days, Now: now})
	})
}
