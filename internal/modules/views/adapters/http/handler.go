package http

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/views/app"
	"github.com/Olmedo1996/omni/internal/modules/views/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/listfilter"
)

// MaxBodyBytes is the largest request body: 15 conditions of 50 values of 500 characters.
const MaxBodyBytes = 512 << 10

// UseCases are the use cases as the handler needs them (*app.Service).
type UseCases interface {
	List(ctx context.Context, typ string) ([]domain.View, error)
	Create(ctx context.Context, typ, name string, f listfilter.Filter, shared bool) (domain.View, error)
	Update(ctx context.Context, id uuid.UUID, name *string, f *listfilter.Filter) (domain.View, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

// Server implements the generated StrictServerInterface for the views tag.
type Server struct{ uc UseCases }

// NewServer returns the views HTTP server.
func NewServer(uc UseCases) *Server { return &Server{uc: uc} }

var _ StrictServerInterface = (*Server)(nil)

// BodyLimit rejects request bodies over MaxBodyBytes.
func BodyLimit(next http.Handler) http.Handler { return http.MaxBytesHandler(next, MaxBodyBytes) }

// ToHTTP translates the domain errors of the use cases. An *httpx.Error passes as it is.
func ToHTTP(err error) error {
	var he *httpx.Error
	var ve *domain.ValidationError
	var rl *app.RateLimitedError
	switch {
	case errors.As(err, &he):
		return he
	case errors.As(err, &ve):
		fields := make([]httpx.FieldError, len(ve.Fields))
		for i, f := range ve.Fields {
			fields[i] = httpx.FieldError{Field: f.Field, Code: f.Code}
		}
		return httpx.Validation(fields...)
	case errors.As(err, &rl):
		return httpx.RateLimited(rl.RetryAfter)
	}
	if e, ok := listfilter.HTTPError(err); ok {
		return e
	}
	for _, m := range []struct {
		err    error
		status int
		code   string
		detail string
	}{
		{domain.ErrNotFound, http.StatusNotFound, httpx.CodeNotFound, ""},
		{domain.ErrForbidden, http.StatusForbidden, httpx.CodeForbidden, "Only admins change the shared views."},
		{domain.ErrNameTaken, http.StatusConflict, "view_name_taken", "Another view has that name."},
		{domain.ErrLimitReached, http.StatusUnprocessableEntity, "view_limit_reached", "The limit of views was reached."},
	} {
		if errors.Is(err, m.err) {
			return httpx.NewError(m.status, m.code, m.detail)
		}
	}
	return httpx.ServiceUnavailable(err)
}

func fromFilter(f ListFilter) listfilter.Filter {
	out := listfilter.Filter{Conditions: make([]listfilter.Condition, len(f.Conditions))}
	for i, c := range f.Conditions {
		out.Conditions[i] = listfilter.Condition{Field: c.Field, Op: string(c.Op)}
		if c.Values != nil {
			out.Conditions[i].Values = *c.Values
		}
	}
	return out
}

func toView(v domain.View) SavedView {
	conds := make([]FilterCondition, len(v.Filter.Conditions))
	for i, c := range v.Filter.Conditions {
		values := c.Values
		if values == nil {
			values = []string{}
		}
		conds[i] = FilterCondition{Field: c.Field, Op: FilterConditionOp(c.Op), Values: &values}
	}
	return SavedView{
		Id: v.ID, Type: ViewType(v.Type), Name: v.Name, Filter: ListFilter{Conditions: conds}, Shared: v.Shared(),
		CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt,
	}
}

func badBody() error { return httpx.BadRequest("A JSON body is required.") }

// ListViews implements GET /api/v1/views.
func (s *Server) ListViews(ctx context.Context, req ListViewsRequestObject) (ListViewsResponseObject, error) {
	vs, err := s.uc.List(ctx, string(req.Params.Type))
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := SavedViewList{Items: make([]SavedView, len(vs))}
	for i, v := range vs {
		out.Items[i] = toView(v)
	}
	return ListViews200JSONResponse(out), nil
}

// CreateView implements POST /api/v1/views.
func (s *Server) CreateView(ctx context.Context, req CreateViewRequestObject) (CreateViewResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	v, err := s.uc.Create(ctx, string(req.Body.Type), req.Body.Name, fromFilter(req.Body.Filter), req.Body.Shared != nil && *req.Body.Shared)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateView201JSONResponse(toView(v)), nil
}

// UpdateView implements PATCH /api/v1/views/{id}.
func (s *Server) UpdateView(ctx context.Context, req UpdateViewRequestObject) (UpdateViewResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	var f *listfilter.Filter
	if req.Body.Filter != nil {
		ff := fromFilter(*req.Body.Filter)
		f = &ff
	}
	v, err := s.uc.Update(ctx, req.Id, req.Body.Name, f)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateView200JSONResponse(toView(v)), nil
}

// DeleteView implements DELETE /api/v1/views/{id}.
func (s *Server) DeleteView(ctx context.Context, req DeleteViewRequestObject) (DeleteViewResponseObject, error) {
	if err := s.uc.Delete(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteView204Response{}, nil
}
