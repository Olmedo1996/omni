package http

import (
	"context"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// Spec 0083: scheduled messages.

func toScheduled(m domain.Scheduled) ScheduledMessage {
	out := ScheduledMessage{
		Id: m.ID, ConversationId: m.ConversationID, AuthorId: m.AuthorID, Body: m.Body, Format: ScheduledMessageFormat(m.Format),
		SendAt: m.SendAt, CancelOnReply: m.CancelOnReply, Status: ScheduledMessageStatus(m.Status), MessageId: m.MessageID,
		Version: m.Version, CreatedAt: m.CreatedAt,
	}
	if m.Reason != "" {
		r := m.Reason
		out.Reason = &r
	}
	return out
}

// ListScheduledMessages implements GET /api/v1/conversations/{id}/scheduled-messages.
func (s *Server) ListScheduledMessages(ctx context.Context, req ListScheduledMessagesRequestObject) (ListScheduledMessagesResponseObject, error) {
	ms, err := s.uc.ListScheduled(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ScheduledMessageList{Items: make([]ScheduledMessage, len(ms))}
	for i, m := range ms {
		out.Items[i] = toScheduled(m)
	}
	return ListScheduledMessages200JSONResponse(out), nil
}

// ScheduleMessage implements POST /api/v1/conversations/{id}/scheduled-messages.
func (s *Server) ScheduleMessage(ctx context.Context, req ScheduleMessageRequestObject) (ScheduleMessageResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	b := req.Body
	in := domain.ScheduleInput{Body: b.Body, SendAt: b.SendAt, CancelOnReply: b.CancelOnReply == nil || *b.CancelOnReply}
	if b.Format != nil {
		in.Format = domain.BodyFormat(*b.Format)
	}
	m, created, err := s.uc.Schedule(ctx, req.Id, in, b.ClientId)
	if err != nil {
		return nil, ToHTTP(err)
	}
	if !created {
		return ScheduleMessage200JSONResponse(toScheduled(m)), nil
	}
	return ScheduleMessage201JSONResponse(toScheduled(m)), nil
}

// UpdateScheduledMessage implements PATCH /api/v1/conversations/{id}/scheduled-messages/{scheduled_id}.
func (s *Server) UpdateScheduledMessage(ctx context.Context, req UpdateScheduledMessageRequestObject) (UpdateScheduledMessageResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	b := req.Body
	in := domain.ScheduleInput{Body: b.Body, SendAt: b.SendAt, CancelOnReply: b.CancelOnReply}
	if b.Format != nil {
		in.Format = domain.BodyFormat(*b.Format)
	}
	m, err := s.uc.UpdateScheduled(ctx, req.Id, req.ScheduledId, in, b.Version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateScheduledMessage200JSONResponse(toScheduled(m)), nil
}

// CancelScheduledMessage implements DELETE /api/v1/conversations/{id}/scheduled-messages/{scheduled_id}.
func (s *Server) CancelScheduledMessage(ctx context.Context, req CancelScheduledMessageRequestObject) (CancelScheduledMessageResponseObject, error) {
	if err := s.uc.CancelScheduled(ctx, req.Id, req.ScheduledId); err != nil {
		return nil, ToHTTP(err)
	}
	return CancelScheduledMessage204Response{}, nil
}
