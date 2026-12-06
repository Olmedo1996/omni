package http

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// MeGetter is the GetMe use case as the handler needs it.
type MeGetter interface {
	Execute(ctx context.Context, userID uuid.UUID) (domain.User, error)
}

// Server implements the generated StrictServerInterface for the identity tag.
type Server struct {
	getMe MeGetter
}

// NewServer returns the identity HTTP server.
func NewServer(getMe MeGetter) *Server { return &Server{getMe: getMe} }

var _ StrictServerInterface = (*Server)(nil)

// GetMe answers 200 with the principal's user, 401 without principal or when the user
// no longer exists (an invalid session), and 503 on any other error (the database).
func (s *Server) GetMe(ctx context.Context, _ GetMeRequestObject) (GetMeResponseObject, error) {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok {
		return GetMe401ApplicationProblemPlusJSONResponse(problem(http.StatusUnauthorized)), nil
	}
	u, err := s.getMe.Execute(ctx, p.UserID)
	switch {
	case errors.Is(err, domain.ErrUserNotFound):
		return GetMe401ApplicationProblemPlusJSONResponse(problem(http.StatusUnauthorized)), nil
	case err != nil:
		return GetMe503ApplicationProblemPlusJSONResponse(problem(http.StatusServiceUnavailable)), nil
	}
	return GetMe200JSONResponse{Id: u.ID, Email: u.Email, DisplayName: u.DisplayName}, nil
}

func problem(status int) Problem {
	p := httpx.NewProblem(status)
	return Problem{Type: p.Type, Title: p.Title, Status: p.Status}
}
