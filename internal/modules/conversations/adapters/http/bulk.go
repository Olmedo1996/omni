package http

import (
	"context"
	"errors"
	"net/http"

	"github.com/Olmedo1996/omni/internal/modules/conversations/app"
	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// BulkConversations implements POST /api/v1/conversations/bulk (spec 0026).
func (s *Server) BulkConversations(ctx context.Context, req BulkConversationsRequestObject) (BulkConversationsResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	b := req.Body
	act := app.BulkAction{Type: string(b.Action.Type), User: b.Action.UserId, Team: b.Action.TeamId}
	if b.Action.Tags != nil {
		act.Tags = *b.Action.Tags
	}
	if b.Action.Priority != nil {
		act.Priority = string(*b.Action.Priority)
	}
	if b.Action.MacroId != nil {
		act.Macro = *b.Action.MacroId
	}
	if b.Action.MacroVersion != nil {
		act.MacroVersion = *b.Action.MacroVersion
	}
	res, err := s.uc.Bulk(ctx, app.BulkRequest{IdempotencyKey: b.IdempotencyKey, Conversations: b.ConversationIds, Action: act})
	if err != nil {
		return nil, bulkError(err)
	}
	out := BulkConversations200JSONResponse{
		OperationId: res.OperationID, Duplicate: res.Duplicate, Items: make([]BulkItem, len(res.Items)),
		Summary: BulkSummary{
			Changed: res.Summary.Changed, Unchanged: res.Summary.Unchanged,
			Failed: res.Summary.Failed, NotProcessed: res.Summary.NotProcessed,
		},
	}
	for i, it := range res.Items {
		item := BulkItem{ConversationId: it.ConversationID, Outcome: BulkOutcome(it.Outcome)}
		if it.Reason != "" {
			r := BulkFailureReason(it.Reason)
			item.Reason = &r
		}
		if it.Detail != "" {
			d := it.Detail
			item.Detail = &d
		}
		out.Items[i] = item
	}
	return out, nil
}

func bulkError(err error) error {
	var ve *domain.BulkValidationError
	if errors.As(err, &ve) {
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
		{domain.ErrTooManyConversations, http.StatusUnprocessableEntity, "too_many_conversations", "At most 100 conversations at a time."},
		{domain.ErrBulkKeyReused, http.StatusConflict, "idempotency_key_reused", "The key was used for another request."},
		{domain.ErrMacroChanged, http.StatusConflict, "macro_changed", "The macro changed. Reload it and try again."},
		{domain.ErrMacroNotFound, http.StatusNotFound, httpx.CodeNotFound, "The macro does not exist."},
	} {
		if errors.Is(err, m.err) {
			return httpx.NewError(m.status, m.code, m.detail)
		}
	}
	return ToHTTP(err)
}
