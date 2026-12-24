package http

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/Olmedo1996/omni/internal/modules/csat/app"
	"github.com/Olmedo1996/omni/internal/modules/csat/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// Server implements the panel routes of the contract with the use cases.
type Server struct{ uc *app.Service }

// NewServer builds the server.
func NewServer(uc *app.Service) *Server { return &Server{uc: uc} }

var _ StrictServerInterface = (*Server)(nil)

// ToHTTP maps the module's errors to problems.
func ToHTTP(err error) error {
	var he *httpx.Error
	var ve *domain.ValidationError
	switch {
	case errors.As(err, &he):
		return he
	case errors.As(err, &ve):
		fields := make([]httpx.FieldError, 0, len(ve.Fields))
		for _, f := range ve.Fields {
			fields = append(fields, httpx.FieldError{Field: f.Field, Code: f.Code})
		}
		return httpx.Validation(fields...)
	case errors.Is(err, domain.ErrNotFound):
		return httpx.NotFound()
	case errors.Is(err, domain.ErrVersionConflict):
		return httpx.NewError(http.StatusConflict, "version_conflict", "The survey changed since you read it.")
	case errors.Is(err, domain.ErrClosed):
		return httpx.NewError(http.StatusGone, "survey_closed", "The survey no longer takes answers.")
	case errors.Is(err, errCursor):
		return httpx.NewError(http.StatusUnprocessableEntity, "invalid_cursor", "The cursor is not of this list.")
	}
	return httpx.ServiceUnavailable(err)
}

func settingsOut(s domain.Settings) InboxCsat {
	tags := s.Tags
	if tags == nil {
		tags = []string{}
	}
	return InboxCsat{Enabled: s.Enabled, Message: s.Message, WindowDays: s.WindowDays, TagRule: InboxCsatTagRule(s.TagRule),
		Tags: tags, Version: s.Version}
}

// GetInboxCsat implements StrictServerInterface.
func (s *Server) GetInboxCsat(ctx context.Context, r GetInboxCsatRequestObject) (GetInboxCsatResponseObject, error) {
	st, err := s.uc.GetSettings(ctx, r.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetInboxCsat200JSONResponse(settingsOut(st)), nil
}

// SaveInboxCsat implements StrictServerInterface.
func (s *Server) SaveInboxCsat(ctx context.Context, r SaveInboxCsatRequestObject) (SaveInboxCsatResponseObject, error) {
	b := r.Body
	st, err := s.uc.SaveSettings(ctx, domain.Settings{InboxID: r.Id, Enabled: b.Enabled, Message: b.Message,
		WindowDays: b.WindowDays, TagRule: domain.TagRule(b.TagRule), Tags: b.Tags, Version: b.Version})
	if err != nil {
		return nil, ToHTTP(err)
	}
	return SaveInboxCsat200JSONResponse(settingsOut(st)), nil
}

func responseOut(r *domain.Response) *CsatResponse {
	if r == nil {
		return nil
	}
	return &CsatResponse{Rating: r.Rating, Comment: r.Comment, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

// GetConversationCsat implements StrictServerInterface.
func (s *Server) GetConversationCsat(ctx context.Context, r GetConversationCsatRequestObject) (GetConversationCsatResponseObject, error) {
	list, err := s.uc.ConversationSurveys(ctx, r.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := CsatSurveyList{Items: make([]CsatSurvey, 0, len(list))}
	for _, v := range list {
		out.Items = append(out.Items, CsatSurvey{Id: v.ID, SentAt: v.SentAt, ExpiresAt: v.ExpiresAt, AssigneeId: v.AssigneeID,
			TeamId: v.TeamID, Response: responseOut(v.Response)})
	}
	return GetConversationCsat200JSONResponse(out), nil
}

func reportOut(rep app.Report) CsatReport {
	from, _ := time.Parse(time.DateOnly, rep.From)
	to, _ := time.Parse(time.DateOnly, rep.To)
	f := rep.Figures
	return CsatReport{Range: ReportRange{From: openapi_types.Date{Time: from}, To: openapi_types.Date{Time: to}},
		TimeZone: rep.TimeZone, Sent: f.Sent, Responses: f.Responses, Satisfied: f.Satisfied, Score: f.Score(),
		ResponseRate: f.ResponseRate(), ByRating: f.ByRating[:]}
}

// GetReportsCsat implements StrictServerInterface.
func (s *Server) GetReportsCsat(ctx context.Context, r GetReportsCsatRequestObject) (GetReportsCsatResponseObject, error) {
	rep, err := s.uc.Report(ctx, app.ReportQuery{From: r.Params.From.String(), To: r.Params.To.String(),
		Inbox: r.Params.InboxId, Team: r.Params.TeamId, Agent: r.Params.AgentId})
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetReportsCsat200JSONResponse(reportOut(rep)), nil
}

// GetMyCsat implements StrictServerInterface.
func (s *Server) GetMyCsat(ctx context.Context, r GetMyCsatRequestObject) (GetMyCsatResponseObject, error) {
	rep, err := s.uc.MyReport(ctx, app.ReportQuery{From: r.Params.From.String(), To: r.Params.To.String()})
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetMyCsat200JSONResponse(reportOut(rep)), nil
}

var errCursor = errors.New("csat: invalid cursor")

// encodeCursor writes where a page ends: the survey's sent time and id.
func encodeCursor(c app.Cursor) string {
	return base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("%d:%s", c.SentAt.UnixMicro(), c.ID)))
}

func decodeCursor(raw string) (app.Cursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return app.Cursor{}, errCursor
	}
	at, id, ok := strings.Cut(string(b), ":")
	if !ok {
		return app.Cursor{}, errCursor
	}
	us, err := strconv.ParseInt(at, 10, 64)
	if err != nil {
		return app.Cursor{}, errCursor
	}
	u, err := uuid.Parse(id)
	if err != nil {
		return app.Cursor{}, errCursor
	}
	return app.Cursor{SentAt: time.UnixMicro(us).UTC(), ID: u}, nil
}

// ListCsatResponses implements StrictServerInterface.
func (s *Server) ListCsatResponses(ctx context.Context, r ListCsatResponsesRequestObject) (ListCsatResponsesResponseObject, error) {
	p := r.Params
	limit := 50
	if p.Limit != nil {
		limit = *p.Limit
	}
	var after *app.Cursor
	if p.Cursor != nil && *p.Cursor != "" {
		c, err := decodeCursor(*p.Cursor)
		if err != nil {
			return nil, ToHTTP(err)
		}
		after = &c
	}
	// One more than the page says whether another follows.
	lines, err := s.uc.Responses(ctx, app.ReportQuery{From: p.From.String(), To: p.To.String(), Inbox: p.InboxId,
		Team: p.TeamId, Agent: p.AgentId, Rating: p.Rating}, after, limit+1)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := CsatResponseList{Items: make([]CsatResponseLine, 0, min(len(lines), limit))}
	if len(lines) > limit {
		last := lines[limit-1]
		next := encodeCursor(app.Cursor{SentAt: last.SentAt, ID: last.SurveyID})
		out.NextCursor = &next
		lines = lines[:limit]
	}
	for _, l := range lines {
		out.Items = append(out.Items, CsatResponseLine{SurveyId: l.SurveyID, ConversationId: l.ConversationID,
			ConversationNumber: l.Number, ContactName: l.ContactName, InboxId: l.InboxID, TeamId: l.TeamID,
			AssigneeId: l.AssigneeID, SentAt: l.SentAt, Rating: l.Rating, Comment: l.Comment, RespondedAt: l.RespondedAt})
	}
	return ListCsatResponses200JSONResponse(out), nil
}
