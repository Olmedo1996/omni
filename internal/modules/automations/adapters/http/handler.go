package http

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/automations/app"
	"github.com/Olmedo1996/omni/internal/modules/automations/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// MaxBodyBytes is the largest request body: ten actions of up to 4096 characters plus 20
// conditions.
const MaxBodyBytes = 96 << 10

// UseCases are the use cases as the handler needs them (*app.Service). Each one checks its
// own permission: the handler does not.
type UseCases interface {
	List(ctx context.Context) ([]app.RuleView, error)
	Get(ctx context.Context, id uuid.UUID) (app.RuleView, error)
	Create(ctx context.Context, f domain.Fields, active bool) (domain.Rule, error)
	Update(ctx context.Context, id uuid.UUID, version int32, f domain.Fields) (domain.Rule, error)
	SetActive(ctx context.Context, id uuid.UUID, active bool) (domain.Rule, error)
	Clone(ctx context.Context, id uuid.UUID, prefix string) (domain.Rule, error)
	Delete(ctx context.Context, id uuid.UUID) error
	Reorder(ctx context.Context, ids []uuid.UUID) error
	Test(ctx context.Context, f domain.Fields) (app.TestResult, error)
	Runs(ctx context.Context, rule uuid.UUID, after *app.RunCursor, limit int) (app.RunsPage, error)
	GetAutoReplies(ctx context.Context, inbox uuid.UUID) (domain.AutoReplies, error)
	SaveAutoReplies(ctx context.Context, inbox uuid.UUID, a domain.AutoReplies) (domain.AutoReplies, error)
}

// Server implements the generated StrictServerInterface for the automations tag.
type Server struct{ uc UseCases }

// NewServer returns the automations HTTP server.
func NewServer(uc UseCases) *Server { return &Server{uc: uc} }

var _ StrictServerInterface = (*Server)(nil)

// BodyLimit rejects request bodies over MaxBodyBytes.
func BodyLimit(next http.Handler) http.Handler { return http.MaxBytesHandler(next, MaxBodyBytes) }

// ToHTTP translates the domain errors of the use cases (spec 0031 §7). An *httpx.Error
// passes as it is; anything else is a 503.
func ToHTTP(err error) error {
	var he *httpx.Error
	var ve *domain.ValidationError
	switch {
	case errors.As(err, &he):
		return he
	case errors.As(err, &ve):
		fields := make([]httpx.FieldError, len(ve.Fields))
		for i, f := range ve.Fields {
			fields[i] = httpx.FieldError{Field: f.Field, Code: f.Code}
		}
		return httpx.Validation(fields...)
	}
	for _, m := range []struct {
		err    error
		status int
		code   string
		detail string
	}{
		{domain.ErrNotFound, http.StatusNotFound, httpx.CodeNotFound, ""},
		{domain.ErrForbidden, http.StatusForbidden, httpx.CodeForbidden, "Only admins manage automation rules."},
		{domain.ErrNameTaken, http.StatusConflict, "automation_name_taken", "Another rule has that name."},
		{domain.ErrVersionConflict, http.StatusConflict, "version_conflict", "Somebody else changed it; reload it."},
		{domain.ErrLimitReached, http.StatusUnprocessableEntity, "limit_reached", "The company has the most rules allowed."},
		{domain.ErrInvalidOrder, http.StatusUnprocessableEntity, "invalid_order", "The order must name every rule once."},
	} {
		if errors.Is(err, m.err) {
			return httpx.NewError(m.status, m.code, m.detail)
		}
	}
	return httpx.ServiceUnavailable(err)
}

func badBody() error { return httpx.BadRequest("A JSON body is required.") }

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func fromConditions(in []AutomationCondition) []domain.Condition {
	out := make([]domain.Condition, len(in))
	for i, c := range in {
		out[i] = domain.Condition{Field: string(c.Field), Op: string(c.Op), Values: deref(c.Values)}
	}
	return out
}

func fromGroup(g AutomationConditions) domain.Group {
	out := domain.Group{Match: string(g.Match), Conditions: fromConditions(g.Conditions)}
	for _, sg := range deref(g.Groups) {
		out.Groups = append(out.Groups, domain.Group{Match: string(sg.Match), Conditions: fromConditions(sg.Conditions)})
	}
	return out
}

func fromActions(in []AutomationAction) []domain.Action {
	out := make([]domain.Action, len(in))
	for i, a := range in {
		out[i] = domain.Action{
			Type: domain.ActionType(a.Type), Body: deref(a.Body), Tags: deref(a.Tags), Priority: string(deref(a.Priority)),
			TeamID: a.TeamId, UserID: a.UserId, Hours: deref(a.Hours), Until: string(deref(a.Until)), PolicyID: a.PolicyId,
			FlowID: a.FlowId,
		}
		if o := a.Options; o != nil {
			out[i].Options = &domain.Options{ListButton: deref(o.ListButton), Items: make([]domain.Option, len(o.Items))}
			for j, it := range o.Items {
				out[i].Options.Items[j] = domain.Option{Title: it.Title, Description: deref(it.Description)}
			}
		}
	}
	return out
}

func fromFields(b AutomationRuleFields) domain.Fields {
	return domain.Fields{
		Name: b.Name, Description: deref(b.Description), Event: domain.Event(b.Event), WaitMinutes: b.WaitMinutes,
		Conditions: fromGroup(b.Conditions), Actions: fromActions(b.Actions), StopAfterMatch: deref(b.StopAfterMatch),
	}
}

func toConditions(in []domain.Condition) []AutomationCondition {
	out := make([]AutomationCondition, len(in))
	for i, c := range in {
		out[i] = AutomationCondition{Field: AutomationConditionField(c.Field), Op: AutomationConditionOp(c.Op)}
		if len(c.Values) > 0 {
			v := c.Values
			out[i].Values = &v
		}
	}
	return out
}

func toGroup(g domain.Group) AutomationConditions {
	match := g.Match
	if match == "" {
		match = domain.MatchAll
	}
	out := AutomationConditions{Match: AutomationMatch(match), Conditions: toConditions(g.Conditions)}
	if len(g.Groups) > 0 {
		sgs := make([]AutomationSubgroup, len(g.Groups))
		for i, sg := range g.Groups {
			sgs[i] = AutomationSubgroup{Match: AutomationMatch(sg.Match), Conditions: toConditions(sg.Conditions)}
		}
		out.Groups = &sgs
	}
	return out
}

func toActions(in []domain.Action) []AutomationAction {
	out := make([]AutomationAction, len(in))
	for i, a := range in {
		o := AutomationAction{Type: AutomationActionType(a.Type), TeamId: a.TeamID, UserId: a.UserID, PolicyId: a.PolicyID, FlowId: a.FlowID}
		if a.Body != "" {
			o.Body = &a.Body
		}
		if len(a.Tags) > 0 {
			t := a.Tags
			o.Tags = &t
		}
		if a.Priority != "" {
			p := AutomationActionPriority(a.Priority)
			o.Priority = &p
		}
		if a.Hours > 0 {
			h := a.Hours
			o.Hours = &h
		}
		if a.Until != "" {
			u := AutomationActionUntil(a.Until)
			o.Until = &u
		}
		if a.Options != nil {
			opts := OptionsToSend{Items: make([]OptionToSend, len(a.Options.Items))}
			if a.Options.ListButton != "" {
				b := a.Options.ListButton
				opts.ListButton = &b
			}
			for j, it := range a.Options.Items {
				opts.Items[j] = OptionToSend{Title: it.Title}
				if it.Description != "" {
					d := it.Description
					opts.Items[j].Description = &d
				}
			}
			o.Options = &opts
		}
		out[i] = o
	}
	return out
}

func toRule(v app.RuleView) AutomationRule {
	r := v.Rule
	return AutomationRule{
		Id: r.ID, Name: r.Name, Description: r.Description, Event: AutomationEvent(r.Event), WaitMinutes: r.WaitMinutes,
		Conditions: toGroup(r.Conditions), Actions: toActions(r.Actions), Position: r.Position,
		StopAfterMatch: r.StopAfterMatch, Active: r.Active, Broken: v.Broken, LastActedAt: v.LastActed,
		Version: r.Version, UpdatedAt: r.UpdatedAt,
	}
}

// ListAutomations implements GET /api/v1/automations.
func (s *Server) ListAutomations(ctx context.Context, _ ListAutomationsRequestObject) (ListAutomationsResponseObject, error) {
	rs, err := s.uc.List(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := AutomationRuleList{Items: make([]AutomationRule, len(rs))}
	for i, r := range rs {
		out.Items[i] = toRule(r)
	}
	return ListAutomations200JSONResponse(out), nil
}

// GetAutomation implements GET /api/v1/automations/{id}.
func (s *Server) GetAutomation(ctx context.Context, req GetAutomationRequestObject) (GetAutomationResponseObject, error) {
	r, err := s.uc.Get(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetAutomation200JSONResponse(toRule(r)), nil
}

// CreateAutomation implements POST /api/v1/automations: a new rule is saved inactive (§4).
func (s *Server) CreateAutomation(ctx context.Context, req CreateAutomationRequestObject) (CreateAutomationResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	r, err := s.uc.Create(ctx, fromFields(*req.Body), false)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateAutomation201JSONResponse(toRule(app.RuleView{Rule: r})), nil
}

// UpdateAutomation implements PUT /api/v1/automations/{id}.
func (s *Server) UpdateAutomation(ctx context.Context, req UpdateAutomationRequestObject) (UpdateAutomationResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	b := req.Body
	f := fromFields(AutomationRuleFields{
		Name: b.Name, Description: b.Description, Event: b.Event, WaitMinutes: b.WaitMinutes, Conditions: b.Conditions,
		Actions: b.Actions, StopAfterMatch: b.StopAfterMatch,
	})
	if _, err := s.uc.Update(ctx, req.Id, b.Version, f); err != nil {
		return nil, ToHTTP(err)
	}
	v, err := s.uc.Get(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateAutomation200JSONResponse(toRule(v)), nil
}

// SetAutomationActive implements PATCH /api/v1/automations/{id}/active.
func (s *Server) SetAutomationActive(ctx context.Context, req SetAutomationActiveRequestObject) (SetAutomationActiveResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	if _, err := s.uc.SetActive(ctx, req.Id, req.Body.Active); err != nil {
		return nil, ToHTTP(err)
	}
	v, err := s.uc.Get(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return SetAutomationActive200JSONResponse(toRule(v)), nil
}

// CloneAutomation implements POST /api/v1/automations/{id}/clone.
func (s *Server) CloneAutomation(ctx context.Context, req CloneAutomationRequestObject) (CloneAutomationResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	prefix := strings.TrimSpace(req.Body.Prefix)
	if prefix == "" || len([]rune(prefix)) > 30 {
		return nil, httpx.Validation(httpx.FieldError{Field: "prefix", Code: "invalid"})
	}
	r, err := s.uc.Clone(ctx, req.Id, prefix)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CloneAutomation201JSONResponse(toRule(app.RuleView{Rule: r})), nil
}

// DeleteAutomation implements DELETE /api/v1/automations/{id}.
func (s *Server) DeleteAutomation(ctx context.Context, req DeleteAutomationRequestObject) (DeleteAutomationResponseObject, error) {
	if err := s.uc.Delete(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteAutomation204Response{}, nil
}

// ReorderAutomations implements PUT /api/v1/automations/order.
func (s *Server) ReorderAutomations(ctx context.Context, req ReorderAutomationsRequestObject) (ReorderAutomationsResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	if err := s.uc.Reorder(ctx, req.Body.Ids); err != nil {
		return nil, ToHTTP(err)
	}
	return ReorderAutomations204Response{}, nil
}

// TestAutomation implements POST /api/v1/automations/test: it changes nothing (P6).
func (s *Server) TestAutomation(ctx context.Context, req TestAutomationRequestObject) (TestAutomationResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	res, err := s.uc.Test(ctx, fromFields(*req.Body))
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := AutomationTestResult{Sample: res.Sample, Matched: res.Matched, Items: make([]AutomationTestMatch, len(res.Items))}
	for i, m := range res.Items {
		out.Items[i] = AutomationTestMatch{ConversationId: m.ConversationID, Number: m.Number, ContactName: m.ContactName, Actions: toActions(m.Actions)}
	}
	return TestAutomation200JSONResponse(out), nil
}

// encodeCursor and decodeCursor keep the position of a page of history opaque.
func encodeCursor(c app.RunCursor) string {
	return base64.RawURLEncoding.EncodeToString([]byte(c.At.UTC().Format(time.RFC3339Nano) + "|" + c.ID.String()))
}

func decodeCursor(s string) (*app.RunCursor, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, false
	}
	at, id, ok := strings.Cut(string(raw), "|")
	if !ok {
		return nil, false
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return nil, false
	}
	u, err := uuid.Parse(id)
	if err != nil {
		return nil, false
	}
	return &app.RunCursor{At: t, ID: u}, true
}

// ListAutomationRuns implements GET /api/v1/automations/{id}/runs.
func (s *Server) ListAutomationRuns(ctx context.Context, req ListAutomationRunsRequestObject) (ListAutomationRunsResponseObject, error) {
	var after *app.RunCursor
	if c := deref(req.Params.Cursor); c != "" {
		var ok bool
		if after, ok = decodeCursor(c); !ok {
			return nil, httpx.NewError(http.StatusUnprocessableEntity, "invalid_cursor", "The cursor is not valid.")
		}
	}
	limit := 50
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	page, err := s.uc.Runs(ctx, req.Id, after, limit)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := AutomationRunList{Items: make([]AutomationRun, len(page.Items))}
	for i, r := range page.Items {
		acts := make([]AutomationActionResult, len(r.Details))
		for j, d := range r.Details {
			acts[j] = AutomationActionResult{Index: d.Index, Type: AutomationActionType(d.Type), Result: AutomationActionResultResult(d.Result)}
			if d.Reason != "" {
				reason := AutomationActionResultReason(d.Reason)
				acts[j].Reason = &reason
			}
		}
		out.Items[i] = AutomationRun{
			Id: r.ID, Event: AutomationEvent(r.Event), ConversationId: r.ConversationID, ConversationNumber: r.ConversationNumber,
			RuleVersion: r.RuleVersion, Depth: r.Depth, Outcome: AutomationRunOutcome(r.Outcome), Actions: acts, CreatedAt: r.CreatedAt,
		}
	}
	if page.Next != nil {
		c := encodeCursor(*page.Next)
		out.NextCursor = &c
	}
	return ListAutomationRuns200JSONResponse(out), nil
}

func toAutoReplies(a domain.AutoReplies) InboxAutoReplies {
	out := InboxAutoReplies{
		TimeZone: a.TimeZone, Hours: make([]BusinessDay, len(a.Hours)), GreetingMessage: a.Greeting,
		OutOfOfficeMessage: a.OutOfOffice, AutoResolveHours: a.AutoResolveHours, AutoResolveMessage: a.AutoResolveMessage,
		AutoResolveWaiting: a.AutoResolveWaiting, Version: a.Version,
	}
	for i, d := range a.Hours {
		out.Hours[i] = BusinessDay{Mode: BusinessDayMode(d.Mode)}
		if d.Mode == domain.DayRange {
			o, c := d.Opens, d.Closes
			out.Hours[i].Opens, out.Hours[i].Closes = &o, &c
		}
	}
	return out
}

// GetInboxAutoReplies implements GET /api/v1/inboxes/{id}/auto-replies.
func (s *Server) GetInboxAutoReplies(ctx context.Context, req GetInboxAutoRepliesRequestObject) (GetInboxAutoRepliesResponseObject, error) {
	a, err := s.uc.GetAutoReplies(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetInboxAutoReplies200JSONResponse(toAutoReplies(a)), nil
}

// SaveInboxAutoReplies implements PUT /api/v1/inboxes/{id}/auto-replies.
func (s *Server) SaveInboxAutoReplies(ctx context.Context, req SaveInboxAutoRepliesRequestObject) (SaveInboxAutoRepliesResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	b := req.Body
	a := domain.AutoReplies{
		TimeZone: b.TimeZone, Greeting: b.GreetingMessage, OutOfOffice: b.OutOfOfficeMessage,
		AutoResolveHours: b.AutoResolveHours, AutoResolveMessage: b.AutoResolveMessage, AutoResolveWaiting: b.AutoResolveWaiting,
		Version: b.Version,
	}
	if len(b.Hours) > 0 {
		a.Hours = make(domain.Schedule, len(b.Hours))
		for i, d := range b.Hours {
			a.Hours[i] = domain.Day{Mode: string(d.Mode), Opens: deref(d.Opens), Closes: deref(d.Closes)}
		}
	}
	out, err := s.uc.SaveAutoReplies(ctx, req.Id, a)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return SaveInboxAutoReplies200JSONResponse(toAutoReplies(out)), nil
}
