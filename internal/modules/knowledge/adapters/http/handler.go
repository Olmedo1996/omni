package http

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/knowledge/app"
	"github.com/Olmedo1996/omni/internal/modules/knowledge/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// MaxBodyBytes is the largest request body: an article of 100 000 characters of up to four
// bytes each, and its title.
const MaxBodyBytes = 512 << 10

// UseCases are the use cases as the handler needs them (*app.Service).
type UseCases interface {
	ListSources(ctx context.Context, f app.Filter) ([]domain.Source, bool, error)
	GetSource(ctx context.Context, id uuid.UUID) (domain.Source, error)
	CreateSource(ctx context.Context, f domain.Fields) (domain.Source, error)
	UpdateSource(ctx context.Context, id uuid.UUID, c app.Change) (domain.Source, error)
	DeleteSource(ctx context.Context, id uuid.UUID) error
	Refresh(ctx context.Context, id uuid.UUID) (domain.Source, error)
	Search(ctx context.Context, query string) ([]domain.Match, error)
}

// Server implements the generated StrictServerInterface for the knowledge tag.
type Server struct{ uc UseCases }

// NewServer returns the knowledge HTTP server.
func NewServer(uc UseCases) *Server { return &Server{uc: uc} }

var _ StrictServerInterface = (*Server)(nil)

// BodyLimit rejects request bodies over MaxBodyBytes.
func BodyLimit(next http.Handler) http.Handler { return http.MaxBytesHandler(next, MaxBodyBytes) }

// ToHTTP translates the domain errors of the use cases. An *httpx.Error passes as it is.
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
		{domain.ErrVersionConflict, http.StatusConflict, "version_conflict", "The source changed since it was read."},
		{domain.ErrURLTaken, http.StatusConflict, "knowledge_url_taken", "That page is already in the knowledge base."},
		{domain.ErrLimit, http.StatusUnprocessableEntity, "knowledge_limit_reached", "The knowledge base is full."},
	} {
		if errors.Is(err, m.err) {
			return httpx.NewError(m.status, m.code, m.detail)
		}
	}
	return httpx.ServiceUnavailable(err)
}

func toSource(s domain.Source) KnowledgeSource {
	out := KnowledgeSource{
		Id: s.ID, Kind: KnowledgeKind(s.Kind), Title: s.Title, Body: s.Body, Status: KnowledgeStatus(s.Status),
		FetchedAt: s.FetchedAt, Version: s.Version, Chunks: s.Chunks, Embedded: s.Embedded,
		CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
	if s.URL != "" {
		u := s.URL
		out.Url = &u
	}
	if s.Failure != "" {
		f := KnowledgeSourceFailure(s.Failure)
		out.Failure = &f
	}
	return out
}

func badBody() error { return httpx.BadRequest("A JSON body is required.") }

func str(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// ListKnowledgeSources implements GET /api/v1/knowledge/sources.
func (s *Server) ListKnowledgeSources(ctx context.Context, req ListKnowledgeSourcesRequestObject) (ListKnowledgeSourcesResponseObject, error) {
	f := app.Filter{Query: str(req.Params.Q)}
	if req.Params.Kind != nil {
		f.Kind = domain.Kind(*req.Params.Kind)
	}
	if req.Params.Status != nil {
		f.Status = domain.Status(*req.Params.Status)
	}
	list, semantic, err := s.uc.ListSources(ctx, f)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := KnowledgeSourceList{Items: make([]KnowledgeSource, len(list)), Semantic: semantic}
	for i, src := range list {
		out.Items[i] = toSource(src)
	}
	return ListKnowledgeSources200JSONResponse(out), nil
}

// CreateKnowledgeSource implements POST /api/v1/knowledge/sources.
func (s *Server) CreateKnowledgeSource(ctx context.Context, req CreateKnowledgeSourceRequestObject) (CreateKnowledgeSourceResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	src, err := s.uc.CreateSource(ctx, domain.Fields{
		Kind: domain.Kind(req.Body.Kind), Title: str(req.Body.Title), Body: str(req.Body.Body), URL: str(req.Body.Url),
		Publish: req.Body.Publish != nil && *req.Body.Publish,
	})
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateKnowledgeSource201JSONResponse(toSource(src)), nil
}

// GetKnowledgeSource implements GET /api/v1/knowledge/sources/{id}.
func (s *Server) GetKnowledgeSource(ctx context.Context, req GetKnowledgeSourceRequestObject) (GetKnowledgeSourceResponseObject, error) {
	src, err := s.uc.GetSource(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetKnowledgeSource200JSONResponse(toSource(src)), nil
}

// UpdateKnowledgeSource implements PATCH /api/v1/knowledge/sources/{id}.
func (s *Server) UpdateKnowledgeSource(ctx context.Context, req UpdateKnowledgeSourceRequestObject) (UpdateKnowledgeSourceResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	src, err := s.uc.UpdateSource(ctx, req.Id, app.Change{Title: req.Body.Title, Body: req.Body.Body, Publish: req.Body.Publish, Version: req.Body.Version})
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateKnowledgeSource200JSONResponse(toSource(src)), nil
}

// DeleteKnowledgeSource implements DELETE /api/v1/knowledge/sources/{id}.
func (s *Server) DeleteKnowledgeSource(ctx context.Context, req DeleteKnowledgeSourceRequestObject) (DeleteKnowledgeSourceResponseObject, error) {
	if err := s.uc.DeleteSource(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteKnowledgeSource204Response{}, nil
}

// RefreshKnowledgeSource implements POST /api/v1/knowledge/sources/{id}/refresh.
func (s *Server) RefreshKnowledgeSource(ctx context.Context, req RefreshKnowledgeSourceRequestObject) (RefreshKnowledgeSourceResponseObject, error) {
	src, err := s.uc.Refresh(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return RefreshKnowledgeSource202JSONResponse(toSource(src)), nil
}

// SearchKnowledge implements GET /api/v1/knowledge/search.
func (s *Server) SearchKnowledge(ctx context.Context, req SearchKnowledgeRequestObject) (SearchKnowledgeResponseObject, error) {
	found, err := s.uc.Search(ctx, req.Params.Q)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := KnowledgeSearchResult{Items: make([]KnowledgeMatch, len(found))}
	for i, m := range found {
		out.Items[i] = KnowledgeMatch{SourceId: m.SourceID, Kind: KnowledgeKind(m.Kind), Title: m.Title, Content: m.Content, By: KnowledgeMatchBy(m.By)}
		if m.URL != "" {
			u := m.URL
			out.Items[i].Url = &u
		}
	}
	return SearchKnowledge200JSONResponse(out), nil
}
