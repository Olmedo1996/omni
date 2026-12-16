package http

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/assignments/app"
	"github.com/Olmedo1996/omni/internal/modules/assignments/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// MaxBodyBytes is the largest request body: a status.
const MaxBodyBytes = 1 << 10

// UseCases are the use cases as the handler needs them (*app.Service). Each one checks its
// own permission.
type UseCases interface {
	MyAvailability(ctx context.Context) (domain.Status, error)
	SetMyAvailability(ctx context.Context, s domain.Status) (domain.Status, error)
	Queue(ctx context.Context, inbox uuid.UUID) (app.QueueView, error)
}

// Server implements the generated StrictServerInterface for the assignments tag.
type Server struct{ uc UseCases }

// NewServer returns the assignments HTTP server.
func NewServer(uc UseCases) *Server { return &Server{uc: uc} }

var _ StrictServerInterface = (*Server)(nil)

// BodyLimit rejects request bodies over MaxBodyBytes.
func BodyLimit(next http.Handler) http.Handler { return http.MaxBytesHandler(next, MaxBodyBytes) }

// ToHTTP translates the domain errors. An *httpx.Error passes as it is; anything else is a 503.
func ToHTTP(err error) error {
	var he *httpx.Error
	switch {
	case errors.As(err, &he):
		return he
	case errors.Is(err, domain.ErrNotFound):
		return httpx.NewError(http.StatusNotFound, httpx.CodeNotFound, "")
	case errors.Is(err, domain.ErrInvalidStatus):
		return httpx.Validation(httpx.FieldError{Field: "status", Code: "invalid"})
	}
	return httpx.ServiceUnavailable(err)
}

// GetMyAvailability implements GET /api/v1/me/availability.
func (s *Server) GetMyAvailability(ctx context.Context, _ GetMyAvailabilityRequestObject) (GetMyAvailabilityResponseObject, error) {
	st, err := s.uc.MyAvailability(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetMyAvailability200JSONResponse{Status: AvailabilityStatus(st)}, nil
}

// SetMyAvailability implements PUT /api/v1/me/availability.
func (s *Server) SetMyAvailability(ctx context.Context, req SetMyAvailabilityRequestObject) (SetMyAvailabilityResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	st, err := s.uc.SetMyAvailability(ctx, domain.Status(req.Body.Status))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return SetMyAvailability200JSONResponse{Status: AvailabilityStatus(st)}, nil
}

// GetAssignmentQueue implements GET /api/v1/inboxes/{id}/assignment-queue.
func (s *Server) GetAssignmentQueue(ctx context.Context, req GetAssignmentQueueRequestObject) (GetAssignmentQueueResponseObject, error) {
	v, err := s.uc.Queue(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := AssignmentQueue{
		AutoAssign: v.AutoAssign, MaxPerAgent: v.Max, Waiting: int(v.Waiting),
		Items: make([]QueueConversation, len(v.Items)), Members: make([]QueueMember, len(v.Members)),
	}
	for i, c := range v.Items {
		out.Items[i] = QueueConversation{
			Id: c.ID, Number: c.Number, ContactId: c.ContactID, TeamId: c.TeamID,
			Priority: ConversationPriority(c.Priority), WaitingSince: c.WaitingSince,
		}
		if c.WaitingReason != "" {
			r := WaitingReason(c.WaitingReason)
			out.Items[i].WaitingReason = &r
		}
	}
	for i, m := range v.Members {
		out.Members[i] = QueueMember{
			UserId: m.UserID, AutoAssign: m.AutoAssign, Status: AvailabilityStatus(m.Status), Connected: m.Connected,
			Active: m.Active, ActiveInInbox: m.ActiveInInbox,
		}
	}
	return GetAssignmentQueue200JSONResponse(out), nil
}
