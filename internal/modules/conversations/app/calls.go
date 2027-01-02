package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// The timeline lines of a call (spec 0069): it rang, and it ended (answered or not). TargetID
// names the call. call_permission is the request to call the customer and their answer; it
// names no call.
const (
	EventCallStarted    = "call_started"
	EventCallEnded      = "call_ended"
	EventCallPermission = "call_permission"
)

// CallLine is a line of a call in a conversation's history.
type CallLine struct {
	Conversation, Call uuid.UUID
	Kind               string
	// Fields are what the line shows: for call_ended the state, the reason, the seconds, who
	// answered (empty when nobody did) and the direction; for call_permission what happened (requested,
	// accepted or rejected), until when and whether it is permanent.
	Fields []string
	// Actor is the person who did it; nil for omni or the customer.
	Actor *uuid.UUID
	At    time.Time
}

// CallEvent records a call line in the transaction of ctx and announces the conversation.
func (s *Service) CallEvent(ctx context.Context, l CallLine) error {
	if l.Kind != EventCallStarted && l.Kind != EventCallEnded && l.Kind != EventCallPermission {
		return errors.New("conversations: not a call line")
	}
	c, err := s.d.Repo.Get(ctx, l.Conversation)
	if err != nil {
		return err
	}
	e := domain.Event{ID: s.d.IDs.New(), ConversationID: c.ID, Kind: l.Kind, ActorType: domain.ActorSystem,
		CreatedAt: l.At, Fields: l.Fields}
	if l.Call != uuid.Nil {
		call := l.Call
		e.TargetID = &call
	}
	if l.Actor != nil {
		e.ActorType, e.ActorID = domain.ActorUser, l.Actor
	}
	if err := s.d.Repo.InsertEvent(ctx, e); err != nil {
		return err
	}
	return s.announce(ctx, NoticeConversationUpdated, c, nil)
}

// CallSender labels the missed-call message as its sender (the conversation shows "Llamadas").
const CallSender = "calls"

// SendMissedCall sends the message of a missed call to the customer as omni, in the
// transaction of ctx (spec 0069 §8): sent false, with a problem, when it cannot go (the reply
// window closed, the contact blocked…). A repeat with the same client id sends nothing.
func (s *Service) SendMissedCall(ctx context.Context, conversation uuid.UUID, text, clientID string) (sent bool, problem string, err error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return false, "", domain.ErrForbidden
	}
	ctx = WithAutomation(ctx, Automation{TenantID: tenant, RuleName: CallSender})
	_, created, err := s.Send(ctx, conversation, SendInput{Kind: domain.KindMessage, Body: text, ClientMessageID: clientID})
	if reason := stepProblem(err); reason != "" {
		return false, reason, nil
	}
	return created, "", err
}

// SendCallRecording adds the recording of a call to the conversation as a note of omni
// («Llamadas»), with the file the agent's browser recorded, in the transaction of ctx (spec 0069
// part 3). A repeat with the same client id adds nothing.
func (s *Service) SendCallRecording(ctx context.Context, conversation, agent, file uuid.UUID, clientID string) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return domain.ErrForbidden
	}
	ctx = WithAutomation(ctx, Automation{TenantID: tenant, RuleName: CallSender, FilesOf: agent})
	_, _, err := s.Send(ctx, conversation, SendInput{Kind: domain.KindNote, ClientMessageID: clientID, AttachmentIDs: []uuid.UUID{file}})
	return err
}
