package http

import (
	"context"
	"errors"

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
// Errors are returned as *httpx.Error: httpx.ResponseErrorHandler writes the problem with
// instance, request_id and trace_id, which the typed responses cannot know.
func (s *Server) GetMe(ctx context.Context, _ GetMeRequestObject) (GetMeResponseObject, error) {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok {
		return nil, httpx.Unauthorized()
	}
	u, err := s.getMe.Execute(ctx, p.UserID)
	switch {
	case errors.Is(err, domain.ErrUserNotFound):
		return nil, httpx.Unauthorized()
	case err != nil:
		return nil, httpx.ServiceUnavailable(err)
	}
	// locale, time_zone and email_verified come from the user once T7 adds them to the
	// domain; until then they are the defaults of the users table.
	return GetMe200JSONResponse{Id: u.ID, Email: u.Email, DisplayName: u.DisplayName, Locale: Es, TimeZone: "UTC"}, nil
}
