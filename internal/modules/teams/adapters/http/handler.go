package http

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/teams/app"
	"github.com/Olmedo1996/omni/internal/modules/teams/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// MaxBodyBytes is the largest request body: a name, a description or 50 ids.
const MaxBodyBytes = 8 << 10

// UseCases are the team use cases as the handler needs them (*app.Service). Each one
// checks its own permission: the handler does not.
type UseCases interface {
	List(ctx context.Context) ([]domain.Team, error)
	Get(ctx context.Context, id uuid.UUID) (domain.Team, error)
	Create(ctx context.Context, name string, description *string) (domain.Team, error)
	Update(ctx context.Context, id uuid.UUID, name, description *string, autoAssign *bool) (domain.Team, error)
	Delete(ctx context.Context, id uuid.UUID) error
	ListMembers(ctx context.Context, team uuid.UUID) ([]app.MemberView, error)
	AddMembers(ctx context.Context, team uuid.UUID, users []uuid.UUID) ([]app.MemberView, error)
	RemoveMember(ctx context.Context, team, user uuid.UUID) error
}

// Server implements the generated StrictServerInterface for the teams tag. Errors are
// returned as *httpx.Error, which httpx.ResponseErrorHandler writes as a problem.
type Server struct{ uc UseCases }

// NewServer returns the teams HTTP server.
func NewServer(uc UseCases) *Server { return &Server{uc: uc} }

var _ StrictServerInterface = (*Server)(nil)

// BodyLimit rejects request bodies over MaxBodyBytes.
func BodyLimit(next http.Handler) http.Handler { return http.MaxBytesHandler(next, MaxBodyBytes) }

// ToHTTP translates the domain errors of the use cases (spec 0019 §5). An *httpx.Error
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
		{domain.ErrNameTaken, http.StatusConflict, "team_name_taken", "Another team already has that name."},
		{domain.ErrLimitReached, http.StatusUnprocessableEntity, "team_limit_reached", "The company reached the limit of teams."},
		{domain.ErrInvalidMember, http.StatusUnprocessableEntity, "invalid_member", "A person is not a member of the company."},
	} {
		if errors.Is(err, m.err) {
			return httpx.NewError(m.status, m.code, m.detail)
		}
	}
	return httpx.ServiceUnavailable(err)
}

func badBody() error { return httpx.BadRequest("A JSON body is required.") }

// ListTeams implements GET /api/v1/teams.
func (s *Server) ListTeams(ctx context.Context, _ ListTeamsRequestObject) (ListTeamsResponseObject, error) {
	ts, err := s.uc.List(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := TeamList{Items: make([]Team, len(ts))}
	for i, t := range ts {
		out.Items[i] = toTeam(t)
	}
	return ListTeams200JSONResponse(out), nil
}

// CreateTeam implements POST /api/v1/teams.
func (s *Server) CreateTeam(ctx context.Context, req CreateTeamRequestObject) (CreateTeamResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	t, err := s.uc.Create(ctx, req.Body.Name, req.Body.Description)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateTeam201JSONResponse(toTeam(t)), nil
}

// GetTeam implements GET /api/v1/teams/{id}.
func (s *Server) GetTeam(ctx context.Context, req GetTeamRequestObject) (GetTeamResponseObject, error) {
	t, err := s.uc.Get(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetTeam200JSONResponse(toTeam(t)), nil
}

// UpdateTeam implements PATCH /api/v1/teams/{id}.
func (s *Server) UpdateTeam(ctx context.Context, req UpdateTeamRequestObject) (UpdateTeamResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	t, err := s.uc.Update(ctx, req.Id, req.Body.Name, req.Body.Description, req.Body.AutoAssign)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateTeam200JSONResponse(toTeam(t)), nil
}

// DeleteTeam implements DELETE /api/v1/teams/{id}.
func (s *Server) DeleteTeam(ctx context.Context, req DeleteTeamRequestObject) (DeleteTeamResponseObject, error) {
	if err := s.uc.Delete(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteTeam204Response{}, nil
}

// ListTeamMembers implements GET /api/v1/teams/{id}/members.
func (s *Server) ListTeamMembers(ctx context.Context, req ListTeamMembersRequestObject) (ListTeamMembersResponseObject, error) {
	ms, err := s.uc.ListMembers(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return ListTeamMembers200JSONResponse(toMembers(ms)), nil
}

// AddTeamMembers implements POST /api/v1/teams/{id}/members.
func (s *Server) AddTeamMembers(ctx context.Context, req AddTeamMembersRequestObject) (AddTeamMembersResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	ms, err := s.uc.AddMembers(ctx, req.Id, req.Body.UserIds)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return AddTeamMembers200JSONResponse(toMembers(ms)), nil
}

// RemoveTeamMember implements DELETE /api/v1/teams/{id}/members/{user_id}.
func (s *Server) RemoveTeamMember(ctx context.Context, req RemoveTeamMemberRequestObject) (RemoveTeamMemberResponseObject, error) {
	if err := s.uc.RemoveMember(ctx, req.Id, req.UserId); err != nil {
		return nil, ToHTTP(err)
	}
	return RemoveTeamMember204Response{}, nil
}

func toTeam(t domain.Team) Team {
	return Team{
		Id: t.ID, Name: t.Name, Description: t.Description, MemberCount: t.MemberCount,
		IsMember: t.IsMember, CreatedAt: t.CreatedAt, AutoAssign: t.AutoAssign,
	}
}

func toMembers(ms []app.MemberView) TeamMemberList {
	out := TeamMemberList{Items: make([]TeamMember, len(ms))}
	for i, m := range ms {
		out.Items[i] = TeamMember{UserId: m.UserID, DisplayName: m.DisplayName, Email: m.Email, Role: Role(m.Role), JoinedAt: m.JoinedAt}
	}
	return out
}
