package http

import (
	"context"
	"errors"
	"net/http"

	"github.com/Olmedo1996/omni/internal/modules/apikeys/app"
	"github.com/Olmedo1996/omni/internal/modules/apikeys/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// Server implements the generated strict server with the use cases.
type Server struct{ uc *app.Service }

var _ StrictServerInterface = (*Server)(nil)

// NewServer returns the handlers of the API keys endpoints.
func NewServer(uc *app.Service) *Server { return &Server{uc: uc} }

// ToHTTP translates a use case error into the problem the API answers.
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
	case errors.Is(err, domain.ErrForbidden):
		return httpx.Forbidden()
	case errors.Is(err, domain.ErrNameTaken):
		return httpx.NewError(http.StatusConflict, "name_taken", "Another active key has this name.")
	case errors.Is(err, domain.ErrLimitReached):
		return httpx.NewError(http.StatusConflict, "limit_reached", "The company already has 20 active keys.")
	}
	return httpx.ServiceUnavailable(err)
}

func toAPI(l app.Listed) APIKey {
	return APIKey{
		Id: l.ID, Name: l.Name, Hint: l.Hint, ReadOnly: l.ReadOnly, ExpiresAt: l.ExpiresAt, CreatedBy: l.CreatedBy,
		CreatedByName: l.CreatedByName, CreatedAt: l.CreatedAt, LastUsedAt: l.LastUsedAt, RevokedAt: l.RevokedAt,
		State: APIKeyState(l.State),
	}
}

// ListAPIKeys implements GET /api/v1/api-keys.
func (s *Server) ListAPIKeys(ctx context.Context, _ ListAPIKeysRequestObject) (ListAPIKeysResponseObject, error) {
	keys, err := s.uc.List(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListAPIKeys200JSONResponse{Items: make([]APIKey, len(keys))}
	for i, k := range keys {
		out.Items[i] = toAPI(k)
	}
	return out, nil
}

// CreateAPIKey implements POST /api/v1/api-keys.
func (s *Server) CreateAPIKey(ctx context.Context, req CreateAPIKeyRequestObject) (CreateAPIKeyResponseObject, error) {
	k, secret, err := s.uc.Create(ctx, domain.NewKey{
		Name: req.Body.Name, ReadOnly: req.Body.ReadOnly, ExpiresInDays: int(req.Body.ExpiresInDays),
	})
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateAPIKey201JSONResponse{Key: toAPI(k), Secret: string(secret)}, nil
}

// RevokeAPIKey implements DELETE /api/v1/api-keys/{id}.
func (s *Server) RevokeAPIKey(ctx context.Context, req RevokeAPIKeyRequestObject) (RevokeAPIKeyResponseObject, error) {
	if err := s.uc.Revoke(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return RevokeAPIKey204Response{}, nil
}
