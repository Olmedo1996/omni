package http

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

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
	CreatePDF(ctx context.Context, in app.PDFInput) (domain.Source, error)
	ReplacePDF(ctx context.Context, id uuid.UUID, version int32, in app.PDFInput) (domain.Source, error)
	Search(ctx context.Context, query string) ([]domain.Match, error)
}

// Server implements the generated StrictServerInterface for the knowledge tag.
type Server struct {
	uc   UseCases
	help HelpUseCases
}

// NewServer returns the knowledge HTTP server.
func NewServer(uc UseCases, help HelpUseCases) *Server { return &Server{uc: uc, help: help} }

var _ StrictServerInterface = (*Server)(nil)

// MaxUploadBytes is the largest body of a PDF upload: the file and the multipart overhead.
const MaxUploadBytes = domain.MaxPDFBytes + 64<<10

// BodyLimit rejects request bodies over MaxBodyBytes, or MaxUploadBytes for a PDF upload.
func BodyLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit := int64(MaxBodyBytes)
		switch {
		case strings.HasSuffix(r.URL.Path, "/pdf"):
			limit = MaxUploadBytes
		case strings.HasSuffix(r.URL.Path, "/help-center/logo"):
			limit = MaxLogoUpload
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		next.ServeHTTP(w, r)
	})
}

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
		{domain.ErrSlugTaken, http.StatusConflict, "slug_taken", "That address is already taken."},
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
		CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt, CategoryId: s.CategoryID,
	}
	if s.Kind == domain.KindArticle || s.Kind == domain.KindFAQ {
		public := s.Public
		out.Public = &public
	}
	if s.Slug != "" {
		slug := s.Slug
		out.Slug = &slug
	}
	if s.URL != "" {
		u := s.URL
		out.Url = &u
	}
	if s.FileName != "" {
		n := s.FileName
		out.FileName = &n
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
	f.Category, f.Public = req.Params.CategoryId, req.Params.Public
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
	set, category, err := categoryChange(req.Body.CategoryId)
	if err != nil {
		return nil, err
	}
	src, err := s.uc.UpdateSource(ctx, req.Id, app.Change{
		Title: req.Body.Title, Body: req.Body.Body, Publish: req.Body.Publish, Version: req.Body.Version,
		Public: req.Body.Public, SetCategory: set, Category: category, Slug: req.Body.Slug,
	})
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

// upload is a multipart form of a PDF: the file and its small fields.
type upload struct {
	name   string
	file   []byte
	fields map[string]string
}

var errNoFile = httpx.BadRequest("Send the PDF as multipart/form-data in a part named file.")

// readUpload reads the parts of a PDF upload: the file part (named file) up to the limit of a
// PDF, and the other fields up to 1 KB each.
func readUpload(mr *multipart.Reader) (upload, error) {
	if mr == nil {
		return upload{}, errNoFile
	}
	out := upload{fields: map[string]string{}}
	found := false
	for {
		p, err := mr.NextPart()
		var mbe *http.MaxBytesError
		switch {
		case errors.Is(err, io.EOF):
			if !found {
				return upload{}, errNoFile
			}
			return out, nil
		case errors.As(err, &mbe):
			return upload{}, tooLarge()
		case err != nil:
			return upload{}, errNoFile
		}
		if p.FormName() == "file" {
			found = true
			out.name = p.FileName()
			out.file, err = io.ReadAll(io.LimitReader(p, domain.MaxPDFBytes+1))
		} else {
			var b []byte
			b, err = io.ReadAll(io.LimitReader(p, 1<<10))
			out.fields[p.FormName()] = string(b)
		}
		_ = p.Close()
		if errors.As(err, &mbe) {
			return upload{}, tooLarge()
		}
		if err != nil {
			return upload{}, errNoFile
		}
		if len(out.file) > domain.MaxPDFBytes {
			return upload{}, tooLarge()
		}
	}
}

func tooLarge() error {
	return httpx.NewError(http.StatusRequestEntityTooLarge, "payload_too_large", "A PDF may have up to 10 MB.")
}

func (u upload) input() app.PDFInput {
	return app.PDFInput{
		FileName: u.name, Title: strings.TrimSpace(u.fields["title"]), Publish: u.fields["publish"] != "false",
		File: bytes.NewReader(u.file),
	}
}

// UploadKnowledgePDF implements POST /api/v1/knowledge/sources/pdf.
func (s *Server) UploadKnowledgePDF(ctx context.Context, req UploadKnowledgePDFRequestObject) (UploadKnowledgePDFResponseObject, error) {
	u, err := readUpload(req.Body)
	if err != nil {
		return nil, err
	}
	src, err := s.uc.CreatePDF(ctx, u.input())
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UploadKnowledgePDF201JSONResponse(toSource(src)), nil
}

// ReplaceKnowledgePDF implements PUT /api/v1/knowledge/sources/{id}/pdf.
func (s *Server) ReplaceKnowledgePDF(ctx context.Context, req ReplaceKnowledgePDFRequestObject) (ReplaceKnowledgePDFResponseObject, error) {
	u, err := readUpload(req.Body)
	if err != nil {
		return nil, err
	}
	v, err := strconv.ParseInt(strings.TrimSpace(u.fields["version"]), 10, 32)
	if err != nil || v < 1 {
		return nil, httpx.Validation(httpx.FieldError{Field: "version", Code: "invalid"})
	}
	src, err := s.uc.ReplacePDF(ctx, req.Id, int32(v), u.input())
	if err != nil {
		return nil, ToHTTP(err)
	}
	return ReplaceKnowledgePDF200JSONResponse(toSource(src)), nil
}
