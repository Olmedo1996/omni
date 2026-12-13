package http

import (
	"context"
	"errors"
	"log/slog"
	nethttp "net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/channels/app"
	"github.com/Olmedo1996/omni/internal/modules/channels/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// DiagnosticsUseCases are the diagnostics use cases (*app.Service); each checks its permission.
type DiagnosticsUseCases interface {
	Diagnostics(ctx context.Context, inbox uuid.UUID, status, cursor string, limit int) (app.Diagnostics, error)
	Replay(ctx context.Context, inbox, receipt uuid.UUID) error
}

// Server implements the generated StrictServerInterface for the webhook-diagnostics tag.
type Server struct{ uc DiagnosticsUseCases }

// NewServer returns the diagnostics HTTP server.
func NewServer(uc DiagnosticsUseCases) *Server { return &Server{uc: uc} }

var _ StrictServerInterface = (*Server)(nil)

// MountAPI registers the diagnostics routes on r, behind the API middlewares.
func MountAPI(r chi.Router, uc DiagnosticsUseCases, logger *slog.Logger) {
	HandlerWithOptions(NewStrictHandlerWithOptions(NewServer(uc), nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
		ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(logger),
	}), ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
}

// DiagnosticsToHTTP translates the errors of the diagnostics use cases. An *httpx.Error passes as is.
func DiagnosticsToHTTP(err error) error {
	var he *httpx.Error
	switch {
	case errors.As(err, &he):
		return he
	case errors.Is(err, domain.ErrInboxNotFound), errors.Is(err, domain.ErrReceiptNotFound):
		return httpx.NewError(nethttp.StatusNotFound, httpx.CodeNotFound, "")
	case errors.Is(err, domain.ErrReceiptNotReplayable):
		return httpx.NewError(nethttp.StatusConflict, "receipt_not_replayable", "Only a failed receipt can be replayed.")
	case errors.Is(err, domain.ErrInvalidCursor):
		return httpx.NewError(nethttp.StatusUnprocessableEntity, "invalid_cursor", "The cursor is not valid.")
	case errors.Is(err, domain.ErrInvalidFilter):
		return httpx.NewError(nethttp.StatusUnprocessableEntity, "invalid_status", "The status filter is not valid.")
	}
	return httpx.ServiceUnavailable(err)
}

// ListWebhookReceipts implements GET /api/v1/inboxes/{id}/webhooks.
func (s *Server) ListWebhookReceipts(ctx context.Context, req ListWebhookReceiptsRequestObject) (ListWebhookReceiptsResponseObject, error) {
	var status, cursor string
	var limit int
	{
		p := req.Params
		if p.Status != nil {
			status = string(*p.Status)
		}
		if p.Cursor != nil {
			cursor = *p.Cursor
		}
		if p.Limit != nil {
			limit = *p.Limit
		}
	}
	d, err := s.uc.Diagnostics(ctx, req.Id, status, cursor, limit)
	if err != nil {
		return nil, DiagnosticsToHTTP(err)
	}
	out := WebhookDiagnostics{
		Health: WebhookHealth(d.Health),
		Summary: WebhookSummary{
			Pending: d.Summary.Pending, Processed: d.Summary.Processed,
			Discarded: d.Summary.Discarded, Failed: d.Summary.Failed, LastReceivedAt: d.Summary.LastReceivedAt,
		},
		Items: make([]WebhookReceipt, len(d.Items)),
	}
	for i, r := range d.Items {
		out.Items[i] = WebhookReceipt{
			Id: r.ID, Kind: WebhookReceiptKind(r.Kind), Status: ReceiptStatus(r.Status),
			ProviderEventId: r.ProviderEventID, ReceivedAt: r.ReceivedAt, ProcessedAt: r.ProcessedAt,
			ReplayCount: r.ReplayCount,
		}
		if r.Outcome != "" {
			o := r.Outcome
			out.Items[i].Outcome = &o
		}
	}
	if d.Next != "" {
		out.NextCursor = &d.Next
	}
	return ListWebhookReceipts200JSONResponse(out), nil
}

// ReplayWebhookReceipt implements POST /api/v1/inboxes/{id}/webhooks/{receipt_id}/replay.
func (s *Server) ReplayWebhookReceipt(ctx context.Context, req ReplayWebhookReceiptRequestObject) (ReplayWebhookReceiptResponseObject, error) {
	if err := s.uc.Replay(ctx, req.Id, req.ReceiptId); err != nil {
		return nil, DiagnosticsToHTTP(err)
	}
	return ReplayWebhookReceipt202Response{}, nil
}
