package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// MessageRepository is the persistence of messages, in the transaction of the context.
type MessageRepository interface {
	// AllocateSeq hands out the next position of a conversation whose row the caller holds
	// locked. incoming also moves last_incoming_seq.
	AllocateSeq(ctx context.Context, conversation uuid.UUID, incoming bool, now time.Time) (int64, error)
	Insert(ctx context.Context, m domain.Message) (domain.Message, error)
	ByClientID(ctx context.Context, conversation uuid.UUID, clientID string) (domain.Message, error)
	ByProviderID(ctx context.Context, connection uuid.UUID, providerID string) (domain.Message, error)
	Get(ctx context.Context, id uuid.UUID) (domain.Message, error)
	// List returns up to limit messages with seq < before (0 = from the latest), newest first.
	List(ctx context.Context, conversation uuid.UUID, before int64, limit int) ([]domain.Message, error)
	MarkDispatched(ctx context.Context, id, connection uuid.UUID, providerID string, now time.Time) error
	MarkFailed(ctx context.Context, id uuid.UUID, code string, now time.Time) error
	// Advance moves a delivery state forward; false means it was late, repeated or unknown.
	Advance(ctx context.Context, connection uuid.UUID, providerID string, to domain.Delivery, code string, now time.Time) (bool, error)
}

// Enqueuer queues the delivery of a message in the transaction of ctx.
type Enqueuer interface {
	EnqueueDelivery(ctx context.Context, tenantID, messageID uuid.UUID) error
}

// DeliveryRequest is what a provider needs to send one message.
type DeliveryRequest struct {
	ConnectionID, ContactID, MessageID uuid.UUID
	Provider                           string
	Body                               string
}

// Deliverer sends a message to the provider (a network call, never inside a transaction).
// A failure that retrying cannot fix wraps domain.ErrPermanentDelivery.
type Deliverer interface {
	Deliver(ctx context.Context, r DeliveryRequest) (providerMessageID string, err error)
}

// SendInput is a message or note written by an agent.
type SendInput struct {
	Kind            domain.MessageKind
	Body            string
	ClientMessageID string
	// LastSeenSeq is the last contact message the composer had on screen. When the contact
	// wrote after it, the message is refused (ErrNewMessages) so nobody answers blind.
	LastSeenSeq *int64
}

// Send stores an outgoing message or internal note and queues its delivery, in one
// transaction. It is idempotent per (conversation, ClientMessageID): a retry returns the
// first message with created=false.
func (s *Service) Send(ctx context.Context, conversation uuid.UUID, in SendInput) (m domain.Message, created bool, err error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return m, false, err
	}
	if (in.Kind != domain.KindMessage && in.Kind != domain.KindNote) || domain.ValidateBody(in.Body) != nil || domain.ValidateClientID(in.ClientMessageID) != nil {
		return m, false, domain.ErrInvalidMessage
	}
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		// The row lock turns two requests with the same client id into a queue: the second
		// finds the first one's message. The unique index is the safety net.
		c, err := s.d.Repo.Lock(ctx, conversation)
		if err != nil {
			return err
		}
		if err := s.visible(ctx, a, c); err != nil {
			return err
		}
		prev, err := s.d.Messages.ByClientID(ctx, conversation, in.ClientMessageID)
		switch {
		case err == nil:
			m = prev
			return nil
		case !errors.Is(err, domain.ErrNotFound):
			return err
		}
		delivery := domain.DeliveryNone
		if in.Kind == domain.KindMessage {
			if !c.Status.Active() {
				return domain.ErrConversationResolved
			}
			ok, err := s.d.Contacts.Writable(ctx, c.ContactID)
			if err != nil {
				return err
			}
			if !ok {
				return domain.ErrContactBlocked
			}
			delivery = domain.DeliveryPending
			if only, err := s.d.Inboxes.AssigneeOnly(ctx, c.InboxID); err != nil {
				return err
			} else if only && (c.AssigneeID == nil || *c.AssigneeID != a.UserID) {
				return domain.ErrNotAssignee
			}
			if in.LastSeenSeq != nil && c.LastIncomingSeq > *in.LastSeenSeq {
				return domain.ErrNewMessages
			}
		}
		now := s.d.Clock.Now()
		seq, err := s.d.Messages.AllocateSeq(ctx, conversation, false, now)
		if err != nil {
			return err
		}
		uid, cid := a.UserID, in.ClientMessageID
		m, err = s.d.Messages.Insert(ctx, domain.Message{
			ID: s.d.IDs.New(), ConversationID: conversation, Seq: seq, Direction: domain.DirectionOutgoing, Kind: in.Kind,
			Body: in.Body, SenderType: domain.ActorUser, SenderID: &uid, ClientMessageID: &cid, Delivery: delivery,
			CreatedAt: now, UpdatedAt: now,
		})
		if err != nil {
			return err
		}
		created = true
		if in.Kind == domain.KindMessage {
			if err := s.d.Repo.SetLastMessage(ctx, conversation, domain.Preview(in.Body), string(domain.DirectionOutgoing), true, now); err != nil {
				return err
			}
		}
		if err := s.announce(ctx, NoticeMessageCreated, c, &m); err != nil {
			return err
		}
		if in.Kind == domain.KindMessage {
			return s.d.Enqueuer.EnqueueDelivery(ctx, a.TenantID, m.ID)
		}
		return nil
	})
	return m, created, err
}

// Messages returns a page of the conversation, newest first. before is the seq of the last
// message already shown (0 = from the latest); more reports there are older ones.
func (s *Service) Messages(ctx context.Context, conversation uuid.UUID, before int64, limit int) (list []domain.Message, more bool, err error) {
	a, err := s.d.Auth.Read(ctx)
	if err != nil {
		return nil, false, err
	}
	if limit <= 0 || limit > domain.MaxPageSize {
		limit = 50
	}
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		c, err := s.d.Repo.Get(ctx, conversation)
		if err != nil {
			return err
		}
		if err := s.visible(ctx, a, c); err != nil {
			return err
		}
		list, err = s.d.Messages.List(ctx, conversation, before, limit+1)
		return err
	})
	if len(list) > limit {
		list, more = list[:limit], true
	}
	return list, more, err
}

// IncomingMessage is a message the contact wrote, already accepted by ingestion.
type IncomingMessage struct {
	Inbox, Contact, Connection uuid.UUID
	ProviderMessageID, Body    string
}

// RecordIncoming stores a message of the contact in its conversation (found, reopened or
// created: ADR-0029) inside the transaction of ctx. It is idempotent per provider message
// id: a replay changes nothing, not even reopening a conversation. No permission check:
// the webhook was authenticated by its token and signature.
func (s *Service) RecordIncoming(ctx context.Context, in IncomingMessage) (domain.Message, bool, error) {
	if domain.ValidateBody(in.Body) != nil || in.ProviderMessageID == "" {
		return domain.Message{}, false, domain.ErrInvalidMessage
	}
	if prev, err := s.d.Messages.ByProviderID(ctx, in.Connection, in.ProviderMessageID); err == nil {
		return prev, false, nil
	} else if !errors.Is(err, domain.ErrNotFound) {
		return domain.Message{}, false, err
	}
	o, err := s.FindOrCreate(ctx, in.Inbox, in.Contact, domain.ActorContact, nil)
	if err != nil {
		return domain.Message{}, false, err
	}
	now := s.d.Clock.Now()
	seq, err := s.d.Messages.AllocateSeq(ctx, o.Conversation.ID, true, now)
	if err != nil {
		return domain.Message{}, false, err
	}
	cid, pid := in.Contact, in.ProviderMessageID
	conn := in.Connection
	m, err := s.d.Messages.Insert(ctx, domain.Message{
		ID: s.d.IDs.New(), ConversationID: o.Conversation.ID, Seq: seq, Direction: domain.DirectionIncoming,
		Kind: domain.KindMessage, Body: in.Body, SenderType: domain.ActorContact, SenderID: &cid,
		ConnectionID: &conn, ProviderMessageID: &pid, Delivery: domain.DeliveryNone, CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		return domain.Message{}, false, err
	}
	if err := s.d.Repo.SetLastMessage(ctx, o.Conversation.ID, domain.Preview(in.Body), string(domain.DirectionIncoming), false, now); err != nil {
		return domain.Message{}, false, err
	}
	return m, true, s.announce(ctx, NoticeMessageCreated, o.Conversation, &m)
}

// ApplyDelivery records a delivery state the provider reported for a message omni sent.
// States only move forward; a late, repeated or unknown one is ignored (false).
func (s *Service) ApplyDelivery(ctx context.Context, connection uuid.UUID, providerMessageID string, to domain.Delivery, code string) (bool, error) {
	switch to {
	case domain.DeliverySent, domain.DeliveryDelivered, domain.DeliveryRead, domain.DeliveryFailed:
	default:
		return false, nil
	}
	ok, err := s.d.Messages.Advance(ctx, connection, providerMessageID, to, code, s.d.Clock.Now())
	if err != nil || !ok {
		return false, err
	}
	m, err := s.d.Messages.ByProviderID(ctx, connection, providerMessageID)
	if err != nil {
		return true, err
	}
	return true, s.announceMessage(ctx, NoticeMessageUpdated, m)
}

// Deliver sends one queued message to its provider. The network call happens outside any
// transaction. It is idempotent: a message that is no longer pending is left alone. A
// permanent failure marks the message failed; any other error is returned so River retries.
func (s *Service) Deliver(ctx context.Context, tenantID, messageID uuid.UUID) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenantID {
		return domain.ErrJobTenantMismatch
	}
	var req DeliveryRequest
	skip := false
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		m, err := s.d.Messages.Get(ctx, messageID)
		if errors.Is(err, domain.ErrNotFound) || (err == nil && m.Delivery != domain.DeliveryPending) {
			skip = true
			return nil
		} else if err != nil {
			return err
		}
		c, err := s.d.Repo.Get(ctx, m.ConversationID)
		if err != nil {
			return err
		}
		conn, provider, err := s.d.Inboxes.Channel(ctx, c.InboxID)
		if err != nil {
			return err
		}
		req = DeliveryRequest{ConnectionID: conn, Provider: provider, ContactID: c.ContactID, MessageID: m.ID, Body: m.Body}
		return nil
	})
	if err != nil || skip {
		return err
	}
	providerID, derr := s.d.Deliverer.Deliver(ctx, req) // network: no transaction open
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		now := s.d.Clock.Now()
		switch {
		case derr == nil:
			if err := s.d.Messages.MarkDispatched(ctx, messageID, req.ConnectionID, providerID, now); err != nil {
				return err
			}
			return s.announceStored(ctx, messageID)
		case errors.Is(derr, domain.ErrPermanentDelivery):
			if err := s.d.Messages.MarkFailed(ctx, messageID, "rejected", now); err != nil {
				return err
			}
			return s.announceStored(ctx, messageID)
		}
		return fmt.Errorf("conversations: deliver: %w", derr)
	})
}

// GiveUp marks the message failed once River stops retrying it.
func (s *Service) GiveUp(ctx context.Context, tenantID, messageID uuid.UUID) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenantID {
		return domain.ErrJobTenantMismatch
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.d.Messages.MarkFailed(ctx, messageID, "retries_exhausted", s.d.Clock.Now()); err != nil {
			return err
		}
		return s.announceStored(ctx, messageID)
	})
}

// announceStored announces the current state of a stored message (its delivery changed).
func (s *Service) announceStored(ctx context.Context, id uuid.UUID) error {
	m, err := s.d.Messages.Get(ctx, id)
	if err != nil {
		return err
	}
	return s.announceMessage(ctx, NoticeMessageUpdated, m)
}
