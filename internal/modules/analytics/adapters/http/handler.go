package http

import (
	"context"
	"errors"
	"net/http"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/Olmedo1996/omni/internal/modules/analytics/app"
	"github.com/Olmedo1996/omni/internal/modules/analytics/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// UseCases are the use cases as the handler needs them (*app.Service). Each one checks its
// own permission: the handler does not.
type UseCases interface {
	Live(ctx context.Context, team, inbox *openapi_types.UUID) (app.Live, error)
	LiveAgents(ctx context.Context, team, inbox *openapi_types.UUID) ([]app.LiveAgent, error)
	LiveTeams(ctx context.Context, inbox *openapi_types.UUID) ([]app.LiveTeam, error)
	Summary(ctx context.Context, q app.Query) (app.Summary, error)
	Me(ctx context.Context, from, to string, business bool) (app.Summary, error)
	Series(ctx context.Context, q app.Query, metric, group string) (app.Series, error)
	Table(ctx context.Context, dimension string, q app.Query) (app.Table, error)
	Assistant(ctx context.Context, q app.Query) (app.AssistantReport, error)
	Tone(ctx context.Context, q app.Query) (app.ToneReport, error)
}

// Server implements the generated StrictServerInterface for the reports tag.
type Server struct{ uc UseCases }

// NewServer returns the reports HTTP server.
func NewServer(uc UseCases) *Server { return &Server{uc: uc} }

var _ StrictServerInterface = (*Server)(nil)

// ToHTTP translates the domain errors of the use cases (spec 0033 §7). An *httpx.Error
// passes as it is; anything else is a 503.
func ToHTTP(err error) error {
	var he *httpx.Error
	var rl *domain.RateLimitedError
	var fe *domain.FieldError
	switch {
	case errors.As(err, &he):
		return he
	case errors.As(err, &rl):
		return httpx.RateLimited(rl.RetryAfter)
	case errors.As(err, &fe):
		e := httpx.NewError(http.StatusUnprocessableEntity, fe.Code, "The field "+fe.Field+" is not valid.")
		e.Fields = []httpx.FieldError{{Field: fe.Field, Code: "invalid"}}
		return e
	case errors.Is(err, domain.ErrForbidden):
		return httpx.NewError(http.StatusForbidden, httpx.CodeForbidden, "")
	case errors.Is(err, domain.ErrTimeout):
		return httpx.NewError(http.StatusServiceUnavailable, "report_timeout", "The report took too long. Try a shorter range.")
	}
	return httpx.ServiceUnavailable(err)
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func query(from, to openapi_types.Date, business *bool, agent, team, inbox *openapi_types.UUID) app.Query {
	return app.Query{
		From: from.String(), To: to.String(), Business: deref(business),
		Filter: domain.Filter{Agent: agent, Team: team, Inbox: inbox},
	}
}

func date(t time.Time) openapi_types.Date { return openapi_types.Date{Time: t} }

func rangeOf(r domain.Range) ReportRange { return ReportRange{From: date(r.From), To: date(r.To)} }

func cards(cs []app.Card) []ReportCard {
	out := make([]ReportCard, 0, len(cs))
	for _, c := range cs {
		out = append(out, ReportCard{
			Metric: ReportMetricName(c.Metric.Name), CountedBy: ReportCardCountedBy(c.Metric.CountedBy),
			Time: c.Metric.Time, Count: c.Count, Average: c.Average, Median: c.Median,
		})
	}
	return out
}

func summary(s app.Summary) ReportSummary {
	return ReportSummary{
		Range: rangeOf(s.Range), PreviousRange: rangeOf(s.PreviousRange), TimeZone: s.TimeZone, UpdatedAt: s.UpdatedAt,
		Current: cards(s.Current), Previous: cards(s.Previous),
	}
}

func table(t app.Table) ReportTable {
	out := ReportTable{Range: rangeOf(t.Range), TimeZone: t.TimeZone, Rows: make([]ReportRow, 0, len(t.Rows))}
	for _, r := range t.Rows {
		out.Rows = append(out.Rows, ReportRow{Id: r.ID, Name: r.Name, Gone: r.Gone, Cards: cards(r.Cards)})
	}
	return out
}

// GetReportsLive handles GET /api/v1/reports/live.
func (s *Server) GetReportsLive(ctx context.Context, r GetReportsLiveRequestObject) (GetReportsLiveResponseObject, error) {
	l, err := s.uc.Live(ctx, r.Params.TeamId, r.Params.InboxId)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetReportsLive200JSONResponse{Open: l.Open, Unattended: l.Unattended, Unassigned: l.Unassigned, Pending: l.Pending, Snoozed: l.Snoozed}, nil
}

// GetReportsLiveAgents handles GET /api/v1/reports/live/agents.
func (s *Server) GetReportsLiveAgents(ctx context.Context, r GetReportsLiveAgentsRequestObject) (GetReportsLiveAgentsResponseObject, error) {
	rows, err := s.uc.LiveAgents(ctx, r.Params.TeamId, r.Params.InboxId)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := GetReportsLiveAgents200JSONResponse{Items: make([]ReportLiveAgent, 0, len(rows))}
	for _, a := range rows {
		out.Items = append(out.Items, ReportLiveAgent{UserId: a.UserID, Name: a.Name, Presence: ReportLiveAgentPresence(a.Presence), Open: a.Open, Unattended: a.Unattended})
	}
	return out, nil
}

// GetReportsLiveTeams handles GET /api/v1/reports/live/teams.
func (s *Server) GetReportsLiveTeams(ctx context.Context, r GetReportsLiveTeamsRequestObject) (GetReportsLiveTeamsResponseObject, error) {
	rows, err := s.uc.LiveTeams(ctx, r.Params.InboxId)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := GetReportsLiveTeams200JSONResponse{Items: make([]ReportLiveTeam, 0, len(rows))}
	for _, t := range rows {
		out.Items = append(out.Items, ReportLiveTeam{Id: t.ID, Name: t.Name, Open: t.Open, Unattended: t.Unattended, Unassigned: t.Unassigned})
	}
	return out, nil
}

// GetReportsSummary handles GET /api/v1/reports/summary.
func (s *Server) GetReportsSummary(ctx context.Context, r GetReportsSummaryRequestObject) (GetReportsSummaryResponseObject, error) {
	p := r.Params
	sm, err := s.uc.Summary(ctx, query(p.From, p.To, p.BusinessHours, p.AgentId, p.TeamId, p.InboxId))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetReportsSummary200JSONResponse(summary(sm)), nil
}

// GetReportsAssistant handles GET /api/v1/reports/assistant.
func (s *Server) GetReportsAssistant(ctx context.Context, r GetReportsAssistantRequestObject) (GetReportsAssistantResponseObject, error) {
	p := r.Params
	rep, err := s.uc.Assistant(ctx, query(p.From, p.To, nil, nil, p.TeamId, p.InboxId))
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := GetReportsAssistant200JSONResponse{
		Range: rangeOf(rep.Range), TimeZone: rep.TimeZone, Attended: rep.Attended, HandedOff: rep.HandedOff,
		TakenOver: rep.TakenOver, WithoutHandoff: rep.WithoutHandoff, Reasons: make([]ReportAssistantReason, 0, len(rep.Reasons)),
	}
	for _, x := range rep.Reasons {
		out.Reasons = append(out.Reasons, ReportAssistantReason{Reason: ReportAssistantReasonReason(x.Reason), Count: x.Count})
	}
	return out, nil
}

// GetReportsTone handles GET /api/v1/reports/tone.
func (s *Server) GetReportsTone(ctx context.Context, r GetReportsToneRequestObject) (GetReportsToneResponseObject, error) {
	p := r.Params
	rep, err := s.uc.Tone(ctx, query(p.From, p.To, nil, nil, p.TeamId, p.InboxId))
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := GetReportsTone200JSONResponse{
		Range: rangeOf(rep.Range), TimeZone: rep.TimeZone, Conversations: rep.Conversations,
		PriorityRaises: rep.PriorityRaises, Groups: make([]ReportToneGroup, 0, len(rep.Groups)),
	}
	for _, g := range rep.Groups {
		out.Groups = append(out.Groups, ReportToneGroup{Tone: ReportToneGroupTone(g.Tone), Conversations: g.Conversations,
			Resolved: g.Resolved, ReplySeconds: g.ReplySeconds})
	}
	return out, nil
}

// GetReportsMe handles GET /api/v1/reports/me.
func (s *Server) GetReportsMe(ctx context.Context, r GetReportsMeRequestObject) (GetReportsMeResponseObject, error) {
	p := r.Params
	sm, err := s.uc.Me(ctx, p.From.String(), p.To.String(), deref(p.BusinessHours))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetReportsMe200JSONResponse(summary(sm)), nil
}

// GetReportsSeries handles GET /api/v1/reports/series.
func (s *Server) GetReportsSeries(ctx context.Context, r GetReportsSeriesRequestObject) (GetReportsSeriesResponseObject, error) {
	p := r.Params
	sr, err := s.uc.Series(ctx, query(p.From, p.To, p.BusinessHours, p.AgentId, p.TeamId, p.InboxId), string(p.Metric), string(deref(p.GroupBy)))
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := GetReportsSeries200JSONResponse{
		Range: rangeOf(sr.Range), Metric: ReportMetricName(sr.Metric.Name), GroupBy: ReportSeriesGroupBy(sr.Group),
		Points: make([]ReportPoint, 0, len(sr.Points)),
	}
	for _, pt := range sr.Points {
		out.Points = append(out.Points, ReportPoint{Start: date(pt.Start), Count: pt.Count, Average: pt.Average})
	}
	return out, nil
}

// GetReportsAgents handles GET /api/v1/reports/agents.
func (s *Server) GetReportsAgents(ctx context.Context, r GetReportsAgentsRequestObject) (GetReportsAgentsResponseObject, error) {
	p := r.Params
	t, err := s.uc.Table(ctx, domain.DimensionUser, query(p.From, p.To, p.BusinessHours, nil, nil, nil))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetReportsAgents200JSONResponse(table(t)), nil
}

// GetReportsTeams handles GET /api/v1/reports/teams.
func (s *Server) GetReportsTeams(ctx context.Context, r GetReportsTeamsRequestObject) (GetReportsTeamsResponseObject, error) {
	p := r.Params
	t, err := s.uc.Table(ctx, domain.DimensionTeam, query(p.From, p.To, p.BusinessHours, nil, nil, nil))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetReportsTeams200JSONResponse(table(t)), nil
}

// GetReportsInboxes handles GET /api/v1/reports/inboxes.
func (s *Server) GetReportsInboxes(ctx context.Context, r GetReportsInboxesRequestObject) (GetReportsInboxesResponseObject, error) {
	p := r.Params
	t, err := s.uc.Table(ctx, domain.DimensionBox, query(p.From, p.To, p.BusinessHours, nil, nil, nil))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetReportsInboxes200JSONResponse(table(t)), nil
}
