package app

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// The timeline lines of an order (spec 0067): sent, paid and cancelled, and expired (spec
// 0078). TargetID names the order.
const (
	EventOrderSent      = "order_sent"
	EventOrderPaid      = "order_paid"
	EventOrderCancelled = "order_cancelled"
	EventOrderExpired   = "order_expired"
)

// OrderLine is a line of an order in a conversation's history.
type OrderLine struct {
	Conversation uuid.UUID
	Kind         string
	Order        uuid.UUID
	// Number is the order's number in the company, the line's only field.
	Number int64
	// Actor is the person who did it; nil for omni.
	Actor *uuid.UUID
	At    time.Time
}

// OrderEvent records an order line in the transaction of ctx and announces the conversation.
func (s *Service) OrderEvent(ctx context.Context, l OrderLine) error {
	switch l.Kind {
	case EventOrderSent, EventOrderPaid, EventOrderCancelled, EventOrderExpired:
	default:
		return errors.New("conversations: not an order line")
	}
	c, err := s.d.Repo.Get(ctx, l.Conversation)
	if err != nil {
		return err
	}
	order := l.Order
	e := domain.Event{ID: s.d.IDs.New(), ConversationID: c.ID, Kind: l.Kind, ActorType: domain.ActorSystem,
		TargetID: &order, CreatedAt: l.At, Fields: []string{strconv.FormatInt(l.Number, 10)}}
	if l.Actor != nil {
		e.ActorType, e.ActorID = domain.ActorUser, l.Actor
	}
	if err := s.d.Repo.InsertEvent(ctx, e); err != nil {
		return err
	}
	return s.announce(ctx, NoticeConversationUpdated, c, nil)
}

// SendOrder sends the message of an order as the person of ctx, in the transaction of ctx
// (spec 0067). problem is a reason the person can fix ("reply_window_closed",
// "contact_blocked"…), with no message; a repeat with the same client id returns the first
// message.
func (s *Service) SendOrder(ctx context.Context, conversation uuid.UUID, text, clientID string) (uuid.UUID, string, error) {
	m, _, err := s.Send(ctx, conversation, SendInput{Kind: domain.KindMessage, Body: text, ClientMessageID: clientID})
	if reason := stepProblem(err); reason != "" && !errors.Is(err, domain.ErrForbidden) {
		return uuid.Nil, reason, nil
	}
	if err != nil {
		return uuid.Nil, "", err
	}
	return m.ID, "", nil
}
