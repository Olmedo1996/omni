package http

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/Olmedo1996/omni/internal/modules/sla/app"
	"github.com/Olmedo1996/omni/internal/modules/sla/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// UseCases are the use cases as the handler needs them (*app.Service). Each one checks its
// own permission: the handler does not.
type UseCases interface {
	Policies(ctx context.Context, archived bool) ([]domain.Policy, error)
	CreatePolicy(ctx context.Context, p domain.Policy) (domain.Policy, error)
	UpdatePolicy(ctx context.Context, p domain.Policy) (domain.Policy, error)
	ArchivePolicy(ctx context.Context, id uuid.UUID, restore bool) (domain.Policy, error)
	Apply(ctx context.Context, conversation, policy uuid.UUID) (app.Applied, error)
	Remove(ctx context.Context, conversation uuid.UUID) error
	Report(ctx context.Context, q app.ReportQuery) (app.Report, error)
}

// Server implements the generated StrictServerInterface for the sla tag.
type Server struct{ uc UseCases }

// NewServer returns the SLA HTTP server.
func NewServer(uc UseCases) *Server { return &Server{uc: uc} }

var _ StrictServerInterface = (*Server)(nil)

// ToHTTP translates the domain errors of the use cases (spec 0034 §7). An *httpx.Error passes
// as it is; anything else is a 503.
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
		e := httpx.Validation(fields...)
		if len(ve.Fields) == 1 && ve.Fields[0].Field == "targets" {
			e.Code = "invalid_targets"
		}
		return e
	case errors.Is(err, domain.ErrNotFound):
		return httpx.NotFound()
	case errors.Is(err, domain.ErrForbidden):
		return httpx.Forbidden()
	case errors.Is(err, domain.ErrNameTaken):
		return httpx.NewError(http.StatusConflict, "name_taken", "Another policy has this name.")
	case errors.Is(err, domain.ErrVersionConflict):
		return httpx.NewError(http.StatusConflict, "version_conflict", "The policy changed since you read it.")
	case errors.Is(err, domain.ErrArchived):
		return httpx.NewError(http.StatusUnprocessableEntity, "policy_archived", "The policy is archived.")
	case errors.Is(err, domain.ErrResolved):
		return httpx.NewError(http.StatusUnprocessableEntity, "conversation_resolved", "The conversation is resolved.")
	}
	return httpx.ServiceUnavailable(err)
}

func policyOut(p domain.Policy) SlaPolicy {
	opt := func(v int32) *int32 {
		if v == 0 {
			return nil
		}
		return &v
	}
	return SlaPolicy{
		Id: p.ID, Name: p.Name, Description: p.Description, BusinessHours: p.BusinessHours, Version: p.Version,
		Archived: p.ArchivedAt != nil, CreatedAt: p.CreatedAt,
		FirstResponseSeconds: opt(p.Targets.FirstResponse), NextResponseSeconds: opt(p.Targets.NextResponse),
		ResolutionSeconds: opt(p.Targets.Resolution),
	}
}

func policyIn(in SlaPolicyInput) domain.Policy {
	val := func(v *int32) int32 {
		if v == nil {
			return 0
		}
		return *v
	}
	p := domain.Policy{
		Name: in.Name, Targets: domain.Targets{FirstResponse: val(in.FirstResponseSeconds),
			NextResponse: val(in.NextResponseSeconds), Resolution: val(in.ResolutionSeconds)},
	}
	if in.Description != nil {
		p.Description = *in.Description
	}
	if in.BusinessHours != nil {
		p.BusinessHours = *in.BusinessHours
	}
	if in.Version != nil {
		p.Version = *in.Version
	}
	return p
}

func target(t domain.Target) SlaTargetStatus {
	out := SlaTargetStatus{DueAt: t.DueAt}
	if t.Status != "" {
		s := SlaTargetStatusStatus(t.Status)
		out.Status = &s
	}
	return out
}

// AppliedOut is the running SLA of a conversation as the API shows it, also inside the
// conversation (the conversations module uses it).
func AppliedOut(a app.Applied) ConversationSla {
	return ConversationSla{
		PolicyId: a.PolicyID, PolicyName: a.PolicyName, StartedAt: a.StartedAt,
		FirstResponse: target(a.FirstResponse), NextResponse: target(a.NextResponse), Resolution: target(a.Resolution),
	}
}

// ListSlaPolicies implements StrictServerInterface.
func (s *Server) ListSlaPolicies(ctx context.Context, r ListSlaPoliciesRequestObject) (ListSlaPoliciesResponseObject, error) {
	archived := r.Params.Archived != nil && *r.Params.Archived
	ps, err := s.uc.Policies(ctx, archived)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := SlaPolicyList{Items: make([]SlaPolicy, 0, len(ps))}
	for _, p := range ps {
		out.Items = append(out.Items, policyOut(p))
	}
	return ListSlaPolicies200JSONResponse(out), nil
}

// CreateSlaPolicy implements StrictServerInterface.
func (s *Server) CreateSlaPolicy(ctx context.Context, r CreateSlaPolicyRequestObject) (CreateSlaPolicyResponseObject, error) {
	if r.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	p, err := s.uc.CreatePolicy(ctx, policyIn(*r.Body))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateSlaPolicy201JSONResponse(policyOut(p)), nil
}

// UpdateSlaPolicy implements StrictServerInterface.
func (s *Server) UpdateSlaPolicy(ctx context.Context, r UpdateSlaPolicyRequestObject) (UpdateSlaPolicyResponseObject, error) {
	if r.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	if r.Body.Version == nil {
		return nil, httpx.Validation(httpx.FieldError{Field: "version", Code: "required"})
	}
	in := policyIn(*r.Body)
	in.ID = r.Id
	p, err := s.uc.UpdatePolicy(ctx, in)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateSlaPolicy200JSONResponse(policyOut(p)), nil
}

// ArchiveSlaPolicy implements StrictServerInterface.
func (s *Server) ArchiveSlaPolicy(ctx context.Context, r ArchiveSlaPolicyRequestObject) (ArchiveSlaPolicyResponseObject, error) {
	p, err := s.uc.ArchivePolicy(ctx, r.Id, false)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return ArchiveSlaPolicy200JSONResponse(policyOut(p)), nil
}

// RestoreSlaPolicy implements StrictServerInterface.
func (s *Server) RestoreSlaPolicy(ctx context.Context, r RestoreSlaPolicyRequestObject) (RestoreSlaPolicyResponseObject, error) {
	p, err := s.uc.ArchivePolicy(ctx, r.Id, true)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return RestoreSlaPolicy200JSONResponse(policyOut(p)), nil
}

// ApplyConversationSla implements StrictServerInterface.
func (s *Server) ApplyConversationSla(ctx context.Context, r ApplyConversationSlaRequestObject) (ApplyConversationSlaResponseObject, error) {
	if r.Body == nil {
		return nil, httpx.BadRequest("missing body")
	}
	a, err := s.uc.Apply(ctx, r.Id, r.Body.PolicyId)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return ApplyConversationSla200JSONResponse(AppliedOut(a)), nil
}

// RemoveConversationSla implements StrictServerInterface.
func (s *Server) RemoveConversationSla(ctx context.Context, r RemoveConversationSlaRequestObject) (RemoveConversationSlaResponseObject, error) {
	if err := s.uc.Remove(ctx, r.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return RemoveConversationSla204Response{}, nil
}

// GetReportsSla implements StrictServerInterface.
func (s *Server) GetReportsSla(ctx context.Context, r GetReportsSlaRequestObject) (GetReportsSlaResponseObject, error) {
	rep, err := s.uc.Report(ctx, app.ReportQuery{
		From: r.Params.From.String(), To: r.Params.To.String(),
		Policy: r.Params.PolicyId, Inbox: r.Params.InboxId, Team: r.Params.TeamId, Agent: r.Params.AgentId,
	})
	if err != nil {
		return nil, ToHTTP(err)
	}
	from, _ := time.Parse(time.DateOnly, rep.From)
	to, _ := time.Parse(time.DateOnly, rep.To)
	out := SlaReport{
		Range:    ReportRange{From: openapi_types.Date{Time: from}, To: openapi_types.Date{Time: to}},
		TimeZone: rep.TimeZone, Cycles: rep.Totals.Cycles, Conversations: rep.Totals.Conversations,
		Hit: rep.Totals.Hit, Missed: rep.Totals.Missed, Misses: rep.Totals.Misses,
		Items: make([]SlaReportMiss, 0, len(rep.Misses)),
	}
	for _, m := range rep.Misses {
		out.Items = append(out.Items, SlaReportMiss{
			Kind: SlaReportMissKind(m.Kind), MissedAt: m.MissedAt, DueAt: m.DueAt, ConversationId: m.ConversationID,
			ConversationNumber: m.ConversationNumber, PolicyId: m.PolicyID, PolicyName: m.PolicyName, InboxId: m.InboxID,
			TeamId: m.TeamID, AssigneeId: m.AssigneeID, ContactName: m.ContactName,
		})
	}
	return GetReportsSla200JSONResponse(out), nil
}
