package http

import (
	"context"

	"github.com/Olmedo1996/omni/internal/modules/privacy/app"
	"github.com/Olmedo1996/omni/internal/modules/privacy/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// Spec 0085: the company's retention.

func optDays(n int) *int {
	if n == 0 {
		return nil
	}
	return &n
}

func fromInput(b RetentionInput) domain.Retention {
	r := domain.Retention{KeepTag: b.KeepTag}
	if b.ConversationsDays != nil {
		r.ConversationDays = *b.ConversationsDays
	}
	if b.FilesDays != nil {
		r.FileDays = *b.FilesDays
	}
	return r
}

func toRetention(r app.RetentionSettings) Retention {
	return Retention{
		ConversationsDays: optDays(r.ConversationDays), FilesDays: optDays(r.FileDays), KeepTag: r.KeepTag,
		Version: r.Version, LastRunAt: r.LastRunAt, LastConversations: r.LastConversations, LastFiles: r.LastFiles,
	}
}

// GetRetention implements GET /api/v1/privacy/retention.
func (s *Server) GetRetention(ctx context.Context, _ GetRetentionRequestObject) (GetRetentionResponseObject, error) {
	r, err := s.uc.GetRetention(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetRetention200JSONResponse(toRetention(r)), nil
}

// PutRetention implements PUT /api/v1/privacy/retention.
func (s *Server) PutRetention(ctx context.Context, req PutRetentionRequestObject) (PutRetentionResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	r, err := s.uc.SaveRetention(ctx, fromInput(*req.Body), req.Body.Version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return PutRetention200JSONResponse(toRetention(r)), nil
}

// PreviewRetention implements POST /api/v1/privacy/retention/preview.
func (s *Server) PreviewRetention(ctx context.Context, req PreviewRetentionRequestObject) (PreviewRetentionResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	c, f, err := s.uc.PreviewRetention(ctx, fromInput(*req.Body))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return PreviewRetention200JSONResponse(RetentionPreview{Conversations: c, Files: f}), nil
}
