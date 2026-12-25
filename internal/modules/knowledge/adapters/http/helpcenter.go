package http

import (
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/Olmedo1996/omni/internal/modules/knowledge/app"
	"github.com/Olmedo1996/omni/internal/modules/knowledge/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// HelpUseCases are the help center use cases of the panel (*app.Service).
type HelpUseCases interface {
	HelpCenter(ctx context.Context) (domain.HelpCenter, error)
	SaveHelpCenter(ctx context.Context, in domain.HelpCenter) (domain.HelpCenter, error)
	SetLogo(ctx context.Context, data []byte) (domain.HelpCenter, error)
	DeleteLogo(ctx context.Context) (domain.HelpCenter, error)
	Categories(ctx context.Context) ([]domain.Category, error)
	CreateCategory(ctx context.Context, c domain.Category) (domain.Category, error)
	UpdateCategory(ctx context.Context, id uuid.UUID, ch app.CategoryChange) (domain.Category, error)
	DeleteCategory(ctx context.Context, id uuid.UUID) error
	OrderCategories(ctx context.Context, ids []uuid.UUID) ([]domain.Category, error)
	SourceStats(ctx context.Context, id uuid.UUID) (domain.Stats, error)
}

// MaxLogoUpload is the largest body of a logo upload: the file and the multipart overhead.
const MaxLogoUpload = domain.MaxLogoBytes + 16<<10

func toHelpCenter(h domain.HelpCenter) HelpCenter {
	out := HelpCenter{
		Stored: h.Stored, Enabled: h.Enabled, Slug: h.Slug, Name: h.Name, Welcome: h.Welcome, Color: h.Color,
		WebsiteUrl: h.WebsiteURL, ChatInboxId: h.ChatInboxID, Noindex: h.NoIndex, HasLogo: h.LogoType != "", Version: h.Version,
	}
	if !h.UpdatedAt.IsZero() {
		at := h.UpdatedAt
		out.UpdatedAt = &at
	}
	return out
}

func toCategory(c domain.Category) KnowledgeCategory {
	return KnowledgeCategory{
		Id: c.ID, Name: c.Name, Slug: c.Slug, Description: c.Description, Position: c.Position, Version: c.Version, Sources: c.Sources,
	}
}

func toCategories(list []domain.Category) KnowledgeCategoryList {
	out := KnowledgeCategoryList{Items: make([]KnowledgeCategory, len(list))}
	for i, c := range list {
		out.Items[i] = toCategory(c)
	}
	return out
}

// GetHelpCenter implements GET /api/v1/help-center.
func (s *Server) GetHelpCenter(ctx context.Context, _ GetHelpCenterRequestObject) (GetHelpCenterResponseObject, error) {
	h, err := s.help.HelpCenter(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetHelpCenter200JSONResponse(toHelpCenter(h)), nil
}

// SaveHelpCenter implements PUT /api/v1/help-center.
func (s *Server) SaveHelpCenter(ctx context.Context, req SaveHelpCenterRequestObject) (SaveHelpCenterResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	b := req.Body
	h, err := s.help.SaveHelpCenter(ctx, domain.HelpCenter{
		Enabled: b.Enabled, Slug: b.Slug, Name: b.Name, Welcome: str(b.Welcome), Color: str(b.Color), WebsiteURL: str(b.WebsiteUrl),
		ChatInboxID: b.ChatInboxId, NoIndex: b.Noindex != nil && *b.Noindex, Version: b.Version,
	})
	if err != nil {
		return nil, ToHTTP(err)
	}
	return SaveHelpCenter200JSONResponse(toHelpCenter(h)), nil
}

// UploadHelpCenterLogo implements POST /api/v1/help-center/logo.
func (s *Server) UploadHelpCenterLogo(ctx context.Context, req UploadHelpCenterLogoRequestObject) (UploadHelpCenterLogoResponseObject, error) {
	data, err := readLogo(req.Body)
	if err != nil {
		return nil, err
	}
	h, err := s.help.SetLogo(ctx, data)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UploadHelpCenterLogo200JSONResponse(toHelpCenter(h)), nil
}

var errNoLogo = httpx.BadRequest("Send the image as multipart/form-data in a part named file.")

// readLogo reads the part named file of a logo upload, up to the limit of a logo.
func readLogo(mr *multipart.Reader) ([]byte, error) {
	if mr == nil {
		return nil, errNoLogo
	}
	for {
		p, err := mr.NextPart()
		var mbe *http.MaxBytesError
		switch {
		case errors.Is(err, io.EOF):
			return nil, errNoLogo
		case errors.As(err, &mbe):
			return nil, logoTooLarge()
		case err != nil:
			return nil, errNoLogo
		}
		if p.FormName() != "file" {
			_ = p.Close()
			continue
		}
		data, err := io.ReadAll(io.LimitReader(p, domain.MaxLogoBytes+1))
		_ = p.Close()
		if errors.As(err, &mbe) || len(data) > domain.MaxLogoBytes {
			return nil, logoTooLarge()
		}
		if err != nil {
			return nil, errNoLogo
		}
		return data, nil
	}
}

func logoTooLarge() error {
	return httpx.NewError(http.StatusRequestEntityTooLarge, "payload_too_large", "A logo may have up to 512 KB.")
}

// DeleteHelpCenterLogo implements DELETE /api/v1/help-center/logo.
func (s *Server) DeleteHelpCenterLogo(ctx context.Context, _ DeleteHelpCenterLogoRequestObject) (DeleteHelpCenterLogoResponseObject, error) {
	h, err := s.help.DeleteLogo(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteHelpCenterLogo200JSONResponse(toHelpCenter(h)), nil
}

// ListKnowledgeCategories implements GET /api/v1/knowledge/categories.
func (s *Server) ListKnowledgeCategories(ctx context.Context, _ ListKnowledgeCategoriesRequestObject) (ListKnowledgeCategoriesResponseObject, error) {
	list, err := s.help.Categories(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return ListKnowledgeCategories200JSONResponse(toCategories(list)), nil
}

// CreateKnowledgeCategory implements POST /api/v1/knowledge/categories.
func (s *Server) CreateKnowledgeCategory(ctx context.Context, req CreateKnowledgeCategoryRequestObject) (CreateKnowledgeCategoryResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	c, err := s.help.CreateCategory(ctx, domain.Category{Name: req.Body.Name, Slug: str(req.Body.Slug), Description: str(req.Body.Description)})
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateKnowledgeCategory201JSONResponse(toCategory(c)), nil
}

// UpdateKnowledgeCategory implements PATCH /api/v1/knowledge/categories/{id}.
func (s *Server) UpdateKnowledgeCategory(ctx context.Context, req UpdateKnowledgeCategoryRequestObject) (UpdateKnowledgeCategoryResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	c, err := s.help.UpdateCategory(ctx, req.Id, app.CategoryChange{
		Name: req.Body.Name, Slug: req.Body.Slug, Description: req.Body.Description, Version: req.Body.Version,
	})
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateKnowledgeCategory200JSONResponse(toCategory(c)), nil
}

// DeleteKnowledgeCategory implements DELETE /api/v1/knowledge/categories/{id}.
func (s *Server) DeleteKnowledgeCategory(ctx context.Context, req DeleteKnowledgeCategoryRequestObject) (DeleteKnowledgeCategoryResponseObject, error) {
	if err := s.help.DeleteCategory(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteKnowledgeCategory204Response{}, nil
}

// OrderKnowledgeCategories implements PUT /api/v1/knowledge/categories/order.
func (s *Server) OrderKnowledgeCategories(ctx context.Context, req OrderKnowledgeCategoriesRequestObject) (OrderKnowledgeCategoriesResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	list, err := s.help.OrderCategories(ctx, req.Body.Ids)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return OrderKnowledgeCategories200JSONResponse(toCategories(list)), nil
}

// GetKnowledgeSourceStats implements GET /api/v1/knowledge/sources/{id}/stats.
func (s *Server) GetKnowledgeSourceStats(ctx context.Context, req GetKnowledgeSourceStatsRequestObject) (GetKnowledgeSourceStatsResponseObject, error) {
	st, err := s.help.SourceStats(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := KnowledgeSourceStats{Views: st.Views, Yes: st.Yes, No: st.No}
	if p, ok := st.Helpful(); ok {
		out.Helpful = &p
	}
	out.Days = make([]struct {
		Day   openapi_types.Date `json:"day"`
		Views int                `json:"views"`
	}, len(st.Days))
	for i, d := range st.Days {
		out.Days[i].Day, out.Days[i].Views = openapi_types.Date{Time: d.Day}, d.Views
	}
	return GetKnowledgeSourceStats200JSONResponse(out), nil
}

// categoryChange reads category_id of a source edit: absent stays, empty takes it out.
func categoryChange(raw *string) (set bool, id *uuid.UUID, err error) {
	if raw == nil {
		return false, nil, nil
	}
	v := strings.TrimSpace(*raw)
	if v == "" {
		return true, nil, nil
	}
	u, perr := uuid.Parse(v)
	if perr != nil {
		return false, nil, httpx.Validation(httpx.FieldError{Field: "category_id", Code: "invalid"})
	}
	return true, &u, nil
}
