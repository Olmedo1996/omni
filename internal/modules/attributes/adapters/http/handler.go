package http

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/attributes/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// MaxBodyBytes is the largest request body: 50 options of 60 characters and the texts.
const MaxBodyBytes = 32 << 10

// UseCases are the use cases as the handler needs them (*app.Service). Each one checks its own
// permission: the handler does not.
type UseCases interface {
	List(ctx context.Context, model *domain.Model) ([]domain.Definition, error)
	Create(ctx context.Context, in domain.NewDefinition) (domain.Definition, error)
	Update(ctx context.Context, id uuid.UUID, version int32, p domain.Patch) (domain.Definition, error)
	Usage(ctx context.Context, id uuid.UUID) (int64, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

// Server implements the generated StrictServerInterface for the attributes tag.
type Server struct{ uc UseCases }

// NewServer returns the attributes HTTP server.
func NewServer(uc UseCases) *Server { return &Server{uc: uc} }

var _ StrictServerInterface = (*Server)(nil)

// BodyLimit rejects request bodies over MaxBodyBytes.
func BodyLimit(next http.Handler) http.Handler { return http.MaxBytesHandler(next, MaxBodyBytes) }

// ToHTTP translates the domain errors of the use cases (spec 0038 §4, §7). An *httpx.Error passes
// as it is; anything else is a 503.
func ToHTTP(err error) error {
	var he *httpx.Error
	var ve *domain.ValidationError
	var inUse *domain.OptionInUseError
	switch {
	case errors.As(err, &he):
		return he
	case errors.As(err, &ve):
		fields := make([]httpx.FieldError, len(ve.Fields))
		for i, f := range ve.Fields {
			fields[i] = httpx.FieldError{Field: f.Field, Code: f.Code}
		}
		return httpx.Validation(fields...)
	case errors.As(err, &inUse):
		e := httpx.NewError(http.StatusConflict, "attribute_option_in_use", "Some contacts or conversations hold an option the change removes.")
		e.Meta = map[string]string{"count": strconv.FormatInt(inUse.Count, 10)}
		return e
	}
	for _, m := range []struct {
		err    error
		status int
		code   string
		detail string
	}{
		{domain.ErrNotFound, http.StatusNotFound, httpx.CodeNotFound, ""},
		{domain.ErrDuplicateKey, http.StatusConflict, "attribute_key_taken", "Another attribute of the same model has that key."},
		{domain.ErrKeyBeingCleaned, http.StatusConflict, "attribute_key_being_cleaned", "The values of a deleted attribute with that key are still being removed; try again in a minute."},
		{domain.ErrVersionConflict, http.StatusConflict, "version_conflict", "Somebody else changed it; reload it."},
		{domain.ErrReservedKey, http.StatusUnprocessableEntity, "reserved_attribute_key", "The key is a standard field."},
		{domain.ErrTooMany, http.StatusUnprocessableEntity, "attribute_limit_reached", "The limit of 50 attributes per model was reached."},
	} {
		if errors.Is(err, m.err) {
			return httpx.NewError(m.status, m.code, m.detail)
		}
	}
	return httpx.ServiceUnavailable(err)
}

func badBody() error { return httpx.BadRequest("A JSON body is required.") }

func toDefinition(d domain.Definition) AttributeDefinition {
	opts := make([]AttributeOption, len(d.Options))
	for i, o := range d.Options {
		opts[i] = AttributeOption{Id: o.ID, Label: o.Label}
	}
	inboxes := d.ResolveInboxes
	if inboxes == nil {
		inboxes = []uuid.UUID{}
	}
	return AttributeDefinition{
		Id: d.ID, Model: AttributeModel(d.Model), Key: d.Key, Name: d.Name, Type: AttributeType(d.Type),
		Description: d.Description, Options: opts, RequiredToResolve: d.RequiredToResolve, ResolveInboxIds: inboxes,
		Version: d.Version, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
	}
}

// ListAttributes implements GET /api/v1/attributes.
func (s *Server) ListAttributes(ctx context.Context, req ListAttributesRequestObject) (ListAttributesResponseObject, error) {
	var model *domain.Model
	if req.Params.Model != nil {
		m := domain.Model(*req.Params.Model)
		model = &m
	}
	defs, err := s.uc.List(ctx, model)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := AttributeDefinitionList{Items: make([]AttributeDefinition, len(defs))}
	for i, d := range defs {
		out.Items[i] = toDefinition(d)
	}
	return ListAttributes200JSONResponse(out), nil
}

// CreateAttribute implements POST /api/v1/attributes.
func (s *Server) CreateAttribute(ctx context.Context, req CreateAttributeRequestObject) (CreateAttributeResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	in := domain.NewDefinition{Model: domain.Model(req.Body.Model), Key: req.Body.Key, Name: req.Body.Name, Type: domain.Type(req.Body.Type)}
	if req.Body.Description != nil {
		in.Description = *req.Body.Description
	}
	if req.Body.Options != nil {
		in.Options = *req.Body.Options
	}
	if req.Body.RequiredToResolve != nil {
		in.RequiredToResolve = *req.Body.RequiredToResolve
	}
	if req.Body.ResolveInboxIds != nil {
		in.ResolveInboxes = *req.Body.ResolveInboxIds
	}
	d, err := s.uc.Create(ctx, in)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateAttribute201JSONResponse(toDefinition(d)), nil
}

// UpdateAttribute implements PATCH /api/v1/attributes/{id}.
func (s *Server) UpdateAttribute(ctx context.Context, req UpdateAttributeRequestObject) (UpdateAttributeResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	p := domain.Patch{Name: req.Body.Name, Description: req.Body.Description,
		RequiredToResolve: req.Body.RequiredToResolve, ResolveInboxes: req.Body.ResolveInboxIds}
	if req.Body.Options != nil {
		opts := make([]domain.Option, len(*req.Body.Options))
		for i, o := range *req.Body.Options {
			opts[i] = domain.Option{Label: o.Label}
			if o.Id != nil {
				opts[i].ID = *o.Id
			}
		}
		p.Options = &opts
	}
	d, err := s.uc.Update(ctx, req.Id, req.Body.Version, p)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateAttribute200JSONResponse(toDefinition(d)), nil
}

// GetAttributeUsage implements GET /api/v1/attributes/{id}/usage.
func (s *Server) GetAttributeUsage(ctx context.Context, req GetAttributeUsageRequestObject) (GetAttributeUsageResponseObject, error) {
	n, err := s.uc.Usage(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetAttributeUsage200JSONResponse(AttributeUsage{Count: n}), nil
}

// DeleteAttribute implements DELETE /api/v1/attributes/{id}.
func (s *Server) DeleteAttribute(ctx context.Context, req DeleteAttributeRequestObject) (DeleteAttributeResponseObject, error) {
	if err := s.uc.Delete(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteAttribute204Response{}, nil
}
