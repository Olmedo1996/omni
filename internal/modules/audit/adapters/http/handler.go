package http

import (
	"bytes"
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/audit/app"
	"github.com/Olmedo1996/omni/internal/modules/audit/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// Server implements the generated strict server with the use cases.
type Server struct{ uc *app.Service }

var _ StrictServerInterface = (*Server)(nil)

// NewServer returns the handlers of the audit endpoints.
func NewServer(uc *app.Service) *Server { return &Server{uc: uc} }

// ToHTTP translates a use case error into the problem the API answers.
func ToHTTP(err error) error {
	var he *httpx.Error
	var ve *domain.ValidationError
	var rl *domain.RateLimitedError
	switch {
	case errors.As(err, &he):
		return he
	case errors.As(err, &ve):
		fields := make([]httpx.FieldError, 0, len(ve.Fields))
		for _, f := range ve.Fields {
			fields = append(fields, httpx.FieldError{Field: f.Field, Code: f.Code})
		}
		return httpx.Validation(fields...)
	case errors.As(err, &rl):
		return httpx.RateLimited(rl.RetryAfter)
	case errors.Is(err, domain.ErrInvalidCursor):
		return httpx.Validation(httpx.FieldError{Field: "cursor", Code: "invalid_cursor"})
	case errors.Is(err, domain.ErrForbidden):
		return httpx.Forbidden()
	}
	return httpx.ServiceUnavailable(err)
}

func uid(p *AuditActorID) uuid.UUID {
	if p == nil {
		return uuid.Nil
	}
	return *p
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func filter(actor, target *AuditActorID, action, targetType *string, from, to *AuditFrom) domain.Filter {
	f := domain.Filter{ActorID: uid(actor), TargetID: uid(target), Action: str(action), TargetType: str(targetType)}
	if from != nil {
		f.From = *from
	}
	if to != nil {
		f.To = *to
	}
	return f
}

func toAPI(e domain.Entry) AuditEvent {
	out := AuditEvent{
		Id: e.ID, At: e.At, ActorType: AuditEventActorType(e.ActorType), ActorLabel: e.ActorLabel, Action: e.Action,
		TargetType: e.TargetType, TargetLabel: e.TargetLabel, UserAgent: e.UserAgent, RequestId: e.RequestID,
		Changes: make(map[string]AuditChange, len(e.Changes)),
	}
	if e.ActorID != uuid.Nil {
		id := e.ActorID
		out.ActorId = &id
	}
	if e.TargetID != uuid.Nil {
		id := e.TargetID
		out.TargetId = &id
	}
	if e.IP != "" {
		ip := e.IP
		out.Ip = &ip
	}
	for k, c := range e.Changes {
		if c.Secret {
			t := true
			out.Changes[k] = AuditChange{Changed: &t}
			continue
		}
		out.Changes[k] = AuditChange{Old: c.Old, New: c.New}
	}
	return out
}

// ListAuditEvents implements GET /api/v1/audit-log.
func (s *Server) ListAuditEvents(ctx context.Context, req ListAuditEventsRequestObject) (ListAuditEventsResponseObject, error) {
	p := req.Params
	limit := 0
	if p.Limit != nil {
		limit = *p.Limit
	}
	page, err := s.uc.List(ctx, filter(p.ActorId, p.TargetId, p.Action, p.TargetType, p.From, p.To), str(p.Cursor), limit)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListAuditEvents200JSONResponse{Items: make([]AuditEvent, len(page.Items))}
	for i, e := range page.Items {
		out.Items[i] = toAPI(e)
	}
	if page.Next != nil {
		c := page.Next.Encode()
		out.NextCursor = &c
	}
	return out, nil
}

// ListAuditActions implements GET /api/v1/audit-log/actions.
func (s *Server) ListAuditActions(ctx context.Context, _ ListAuditActionsRequestObject) (ListAuditActionsResponseObject, error) {
	as, err := s.uc.Actions(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListAuditActions200JSONResponse{Items: make([]AuditAction, len(as))}
	for i, a := range as {
		out.Items[i] = AuditAction{Action: a.Action, TargetType: a.TargetType}
	}
	return out, nil
}

// ExportAuditEvents implements GET /api/v1/audit-log/export.
func (s *Server) ExportAuditEvents(ctx context.Context, req ExportAuditEventsRequestObject) (ExportAuditEventsResponseObject, error) {
	p := req.Params
	b, err := s.uc.Export(ctx, filter(p.ActorId, p.TargetId, p.Action, p.TargetType, p.From, p.To))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return ExportAuditEvents200TextcsvResponse{Body: bytes.NewReader(b), ContentLength: int64(len(b))}, nil
}
