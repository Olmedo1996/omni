package http

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/webhooks/app"
	"github.com/Olmedo1996/omni/internal/modules/webhooks/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// Server implements the generated strict server with the use cases.
type Server struct{ uc *app.Service }

var _ StrictServerInterface = (*Server)(nil)

// NewServer returns the handlers of the webhooks endpoints.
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
	case errors.Is(err, domain.ErrVersionConflict):
		return httpx.NewError(http.StatusConflict, "version_conflict", "Somebody else changed it; reload it.")
	case errors.Is(err, domain.ErrLimitReached):
		return httpx.NewError(http.StatusConflict, "limit_reached", "The company already has 20 webhooks.")
	case errors.Is(err, domain.ErrPending):
		return httpx.NewError(http.StatusConflict, "delivery_pending", "The delivery is still being tried.")
	}
	return httpx.ServiceUnavailable(err)
}

func toDelivery(d domain.Delivery) WebhookDelivery {
	return WebhookDelivery{
		Id: d.ID, Event: d.Event, Status: WebhookDeliveryStatus(d.Status), Attempts: d.Attempts,
		LastStatusCode: d.LastStatusCode, LastDurationMs: d.LastDurationMs, LastError: d.LastError,
		NextAttemptAt: d.NextAttemptAt, CreatedAt: d.CreatedAt, DeliveredAt: d.DeliveredAt,
	}
}

func toDetail(d domain.Delivery) WebhookDeliveryDetail {
	x := toDelivery(d)
	return WebhookDeliveryDetail{
		Id: x.Id, Event: x.Event, Status: WebhookDeliveryDetailStatus(x.Status), Attempts: x.Attempts,
		LastStatusCode: x.LastStatusCode, LastDurationMs: x.LastDurationMs, LastError: x.LastError,
		NextAttemptAt: x.NextAttemptAt, CreatedAt: x.CreatedAt, DeliveredAt: x.DeliveredAt, Body: d.Body,
	}
}

func toWebhook(w domain.Webhook, last *domain.Delivery) Webhook {
	events := make([]WebhookEvent, len(w.Events))
	for i, e := range w.Events {
		events[i] = WebhookEvent(e)
	}
	out := Webhook{
		Id: w.ID, Name: w.Name, Url: w.URL, Events: events, InboxIds: w.InboxIDs, Status: WebhookStatus(w.Status),
		PausedAt: w.PausedAt, RotatedUntil: w.RotatedUntil, Version: w.Version, CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt,
	}
	if out.InboxIds == nil {
		out.InboxIds = []uuid.UUID{}
	}
	if last != nil {
		d := toDelivery(*last)
		out.LastDelivery = &d
	}
	return out
}

func toInput(name, url string, events []WebhookEvent, inboxes *[]uuid.UUID) domain.Input {
	in := domain.Input{Name: name, URL: url, Events: make([]string, len(events))}
	for i, e := range events {
		in.Events[i] = string(e)
	}
	if inboxes != nil {
		in.InboxIDs = *inboxes
	}
	return in
}

// ListWebhooks implements GET /api/v1/webhooks.
func (s *Server) ListWebhooks(ctx context.Context, _ ListWebhooksRequestObject) (ListWebhooksResponseObject, error) {
	ws, err := s.uc.List(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListWebhooks200JSONResponse{Items: make([]Webhook, len(ws))}
	for i, w := range ws {
		out.Items[i] = toWebhook(w.Webhook, w.Last)
	}
	return out, nil
}

// CreateWebhook implements POST /api/v1/webhooks.
func (s *Server) CreateWebhook(ctx context.Context, req CreateWebhookRequestObject) (CreateWebhookResponseObject, error) {
	b := req.Body
	w, secret, err := s.uc.Create(ctx, toInput(b.Name, b.Url, b.Events, b.InboxIds))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateWebhook201JSONResponse{Webhook: toWebhook(w, nil), Secret: secret}, nil
}

// GetWebhook implements GET /api/v1/webhooks/{id}.
func (s *Server) GetWebhook(ctx context.Context, req GetWebhookRequestObject) (GetWebhookResponseObject, error) {
	w, err := s.uc.Get(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetWebhook200JSONResponse(toWebhook(w, nil)), nil
}

// UpdateWebhook implements PUT /api/v1/webhooks/{id}.
func (s *Server) UpdateWebhook(ctx context.Context, req UpdateWebhookRequestObject) (UpdateWebhookResponseObject, error) {
	b := req.Body
	w, err := s.uc.Update(ctx, req.Id, b.Version, toInput(b.Name, b.Url, b.Events, b.InboxIds))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateWebhook200JSONResponse(toWebhook(w, nil)), nil
}

// DeleteWebhook implements DELETE /api/v1/webhooks/{id}.
func (s *Server) DeleteWebhook(ctx context.Context, req DeleteWebhookRequestObject) (DeleteWebhookResponseObject, error) {
	if err := s.uc.Delete(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteWebhook204Response{}, nil
}

// RotateWebhookSecret implements POST /api/v1/webhooks/{id}/rotate-secret.
func (s *Server) RotateWebhookSecret(ctx context.Context, req RotateWebhookSecretRequestObject) (RotateWebhookSecretResponseObject, error) {
	w, secret, err := s.uc.Rotate(ctx, req.Id, req.Body.Version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return RotateWebhookSecret200JSONResponse{Webhook: toWebhook(w, nil), Secret: secret}, nil
}

// ResumeWebhook implements POST /api/v1/webhooks/{id}/resume.
func (s *Server) ResumeWebhook(ctx context.Context, req ResumeWebhookRequestObject) (ResumeWebhookResponseObject, error) {
	w, err := s.uc.Resume(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return ResumeWebhook200JSONResponse(toWebhook(w, nil)), nil
}

// TestWebhook implements POST /api/v1/webhooks/{id}/test.
func (s *Server) TestWebhook(ctx context.Context, req TestWebhookRequestObject) (TestWebhookResponseObject, error) {
	d, err := s.uc.Test(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return TestWebhook200JSONResponse(toDetail(d)), nil
}

// ListWebhookDeliveries implements GET /api/v1/webhooks/{id}/deliveries.
func (s *Server) ListWebhookDeliveries(ctx context.Context, req ListWebhookDeliveriesRequestObject) (ListWebhookDeliveriesResponseObject, error) {
	var after *app.Cursor
	if req.Params.Cursor != nil && *req.Params.Cursor != "" {
		c, ok := decodeCursor(*req.Params.Cursor)
		if !ok {
			return nil, httpx.Validation(httpx.FieldError{Field: "cursor", Code: "invalid"})
		}
		after = c
	}
	limit := 0
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	p, err := s.uc.Deliveries(ctx, req.Id, after, limit)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListWebhookDeliveries200JSONResponse{Items: make([]WebhookDeliveryDetail, len(p.Items))}
	for i, d := range p.Items {
		out.Items[i] = toDetail(d)
	}
	if p.Next != nil {
		c := encodeCursor(*p.Next)
		out.NextCursor = &c
	}
	return out, nil
}

// RedeliverWebhookDelivery implements POST /api/v1/webhooks/{id}/deliveries/{delivery}/redeliver.
func (s *Server) RedeliverWebhookDelivery(ctx context.Context, req RedeliverWebhookDeliveryRequestObject) (RedeliverWebhookDeliveryResponseObject, error) {
	d, err := s.uc.Redeliver(ctx, req.Id, req.Delivery)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return RedeliverWebhookDelivery200JSONResponse(toDetail(d)), nil
}

// encodeCursor and decodeCursor keep the position of a page of deliveries opaque.
func encodeCursor(c app.Cursor) string {
	return base64.RawURLEncoding.EncodeToString([]byte(c.At.UTC().Format(time.RFC3339Nano) + "|" + c.ID.String()))
}

func decodeCursor(s string) (*app.Cursor, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, false
	}
	at, id, ok := strings.Cut(string(raw), "|")
	if !ok {
		return nil, false
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return nil, false
	}
	u, err := uuid.Parse(id)
	if err != nil {
		return nil, false
	}
	return &app.Cursor{At: t, ID: u}, true
}
