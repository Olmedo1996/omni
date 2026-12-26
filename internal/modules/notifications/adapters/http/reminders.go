package http

import (
	"context"
	"errors"
	"net/http"

	"github.com/Olmedo1996/omni/internal/modules/notifications/app"
	"github.com/Olmedo1996/omni/internal/modules/notifications/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// remindersToHTTP translates the reminder errors (spec 0052 §7); the rest goes to ToHTTP.
func remindersToHTTP(err error) error {
	var ve *domain.ValidationError
	switch {
	case errors.As(err, &ve):
		fields := make([]httpx.FieldError, len(ve.Fields))
		for i, f := range ve.Fields {
			fields[i] = httpx.FieldError{Field: f.Field, Code: f.Code}
		}
		return httpx.Validation(fields...)
	case errors.Is(err, domain.ErrReminderLimit):
		return httpx.NewError(http.StatusConflict, "reminder_limit", "Too many pending reminders.")
	case errors.Is(err, domain.ErrReminderPerson):
		return httpx.NewError(http.StatusUnprocessableEntity, "reminder_person", "That person cannot see this conversation.")
	}
	return ToHTTP(err)
}

func toReminder(r domain.Reminder) Reminder {
	return Reminder{
		Id: r.ID, ConversationId: r.ConversationID, UserId: r.UserID, CreatedBy: r.CreatedBy, DueAt: r.DueAt,
		Note: r.Note, OnlyIfNoReply: r.OnlyIfNoReply, Status: ReminderStatus(r.Status), NotifiedAt: r.NotifiedAt,
		DoneAt: r.DoneAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

// ListConversationReminders implements StrictServerInterface.
func (s *Server) ListConversationReminders(ctx context.Context, req ListConversationRemindersRequestObject) (ListConversationRemindersResponseObject, error) {
	rs, err := s.uc.ConversationReminders(ctx, req.Id)
	if err != nil {
		return nil, remindersToHTTP(err)
	}
	out := ReminderList{Items: make([]Reminder, len(rs))}
	for i, r := range rs {
		out.Items[i] = toReminder(r)
	}
	return ListConversationReminders200JSONResponse(out), nil
}

// CreateReminder implements StrictServerInterface.
func (s *Server) CreateReminder(ctx context.Context, req CreateReminderRequestObject) (CreateReminderResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	b := req.Body
	in := app.ReminderInput{DueAt: b.DueAt, UserID: b.UserId, OnlyIfNoReply: b.OnlyIfNoReply != nil && *b.OnlyIfNoReply}
	if b.Note != nil {
		in.Note = *b.Note
	}
	if b.ClientId != nil {
		in.ClientID = *b.ClientId
	}
	r, err := s.uc.CreateReminder(ctx, req.Id, in)
	if err != nil {
		return nil, remindersToHTTP(err)
	}
	return CreateReminder201JSONResponse(toReminder(r)), nil
}

// ListMyReminders implements StrictServerInterface.
func (s *Server) ListMyReminders(ctx context.Context, req ListMyRemindersRequestObject) (ListMyRemindersResponseObject, error) {
	status := domain.ReminderPending
	if req.Params.Status != nil {
		status = domain.ReminderStatus(*req.Params.Status)
	}
	var after *app.Cursor
	if req.Params.Cursor != nil && *req.Params.Cursor != "" {
		c, err := decodeCursor(*req.Params.Cursor)
		if err != nil {
			return nil, httpx.BadRequest("The cursor is not one this API gave.")
		}
		after = c
	}
	p, err := s.uc.MyReminders(ctx, status, after)
	if err != nil {
		return nil, remindersToHTTP(err)
	}
	out := ReminderPage{Items: make([]ReminderItem, len(p.Items)), NextCursor: encodeCursor(p.Next)}
	for i, it := range p.Items {
		out.Items[i].Reminder = toReminder(it.Reminder)
		out.Items[i].Conversation.Id = it.ConversationID
		out.Items[i].Conversation.Number = it.ConversationNumber
		out.Items[i].Conversation.ContactId = it.ContactID
		out.Items[i].Conversation.InboxId = it.InboxID
	}
	return ListMyReminders200JSONResponse(out), nil
}

// UpdateReminder implements StrictServerInterface.
func (s *Server) UpdateReminder(ctx context.Context, req UpdateReminderRequestObject) (UpdateReminderResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	ch := app.ReminderChange{DueAt: req.Body.DueAt, Note: req.Body.Note}
	if req.Body.Status != nil {
		st := domain.ReminderStatus(*req.Body.Status)
		ch.Status = &st
	}
	r, err := s.uc.UpdateReminder(ctx, req.Id, ch)
	if err != nil {
		return nil, remindersToHTTP(err)
	}
	return UpdateReminder200JSONResponse(toReminder(r)), nil
}

// DeleteReminder implements StrictServerInterface.
func (s *Server) DeleteReminder(ctx context.Context, req DeleteReminderRequestObject) (DeleteReminderResponseObject, error) {
	if err := s.uc.DeleteReminder(ctx, req.Id); err != nil {
		return nil, remindersToHTTP(err)
	}
	return DeleteReminder204Response{}, nil
}
