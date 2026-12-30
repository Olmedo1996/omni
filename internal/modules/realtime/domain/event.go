// Package domain holds the realtime event envelope (spec 0013). Events carry ids and
// positions, never message text: the client refetches what it is allowed to read.
package domain

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Version of the envelope. Clients ignore events with a version they do not know.
const Version = 1

// Event types.
const (
	ConversationCreated = "conversation.created" // a new conversation exists
	ConversationUpdated = "conversation.updated" // status, version or last activity changed
	MessageCreated      = "message.created"      // a message or note was stored (Seq is its position)
	MessageUpdated      = "message.updated"      // the delivery state of a message changed
	Resync              = "resync"               // events may have been missed: refetch what is on screen
	// InboxHealthChanged: the health of the connection of an inbox changed (spec 0023). It
	// has no conversation; the client refetches the health of the inbox.
	InboxHealthChanged = "inbox.health_changed"
	// ConversationTyping: someone started or stopped writing in a conversation (spec 0028).
	// It is never stored: it goes through the bus and the client forgets it after a while.
	ConversationTyping = "conversation.typing"
	// NotificationChanged: the notifications of one person changed (spec 0030). It goes
	// only to that person (UserID) and carries nothing else: the client refetches.
	NotificationChanged = "notification.changed"
	// AttributesChanged and ViewsChanged: the custom attribute definitions or the shared saved
	// views of the company changed (spec 0038). They go to every member of the company and
	// carry nothing else: the client refetches.
	AttributesChanged = "attributes.changed"
	ViewsChanged      = "views.changed"
	// AIUsageChanged: the AI spending of the company crossed 80 % or 100 % of its monthly budget,
	// or the budget changed (spec 0040). It goes to every member and carries nothing else: the
	// client refetches the usage summary, which says whether the AI is available.
	AIUsageChanged = "ai.usage.changed"
	// KnowledgeChanged: a source of the knowledge base changed, or its chunks or embeddings did
	// (spec 0041). It goes to every member and carries nothing else: the client refetches.
	KnowledgeChanged = "knowledge.changed"
	// DealsChanged: a deal or a pipeline of the sales pipeline changed (spec 0060). It goes to
	// every member and carries nothing else: an open board refetches.
	DealsChanged = "deals.changed"
	// CallsChanged: a call rang, stopped ringing, was answered or ended for one person (spec
	// 0069). It goes only to that person (UserID) and carries nothing else: the client
	// refetches its live calls.
	CallsChanged = "calls.changed"
)

// PerPerson reports whether an event type goes only to the person named by UserID.
func PerPerson(t string) bool { return t == NotificationChanged || t == CallsChanged }

// CompanyWide reports whether an event type goes to every member of the company.
func CompanyWide(t string) bool {
	return t == AttributesChanged || t == ViewsChanged || t == AIUsageChanged || t == KnowledgeChanged || t == DealsChanged
}

// Who is writing in a ConversationTyping event.
const (
	ActorAgent   = "agent"
	ActorVisitor = "visitor"
)

// Event is what the bus carries. TenantID and InboxID decide who receives it and are not
// sent to the client.
type Event struct {
	Type           string     `json:"type"`
	TenantID       uuid.UUID  `json:"tenant_id"`
	InboxID        uuid.UUID  `json:"inbox_id"`
	ConversationID uuid.UUID  `json:"conversation_id"`
	MessageID      *uuid.UUID `json:"message_id,omitempty"`
	Seq            int64      `json:"seq,omitempty"`
	At             time.Time  `json:"at"`
	// ContactID is the contact of the conversation and Internal marks a note (spec 0028):
	// they decide what a widget visitor receives and are not sent to agents.
	ContactID uuid.UUID `json:"contact_id,omitempty"`
	Internal  bool      `json:"internal,omitempty"`
	// Actor and Typing describe a ConversationTyping event.
	Actor  string `json:"actor,omitempty"`
	Typing bool   `json:"typing,omitempty"`
	// UserID is the only person who receives a NotificationChanged or CallsChanged event; it
	// is not sent to the client.
	UserID uuid.UUID `json:"user_id,omitempty"`
}

// ErrInvalid means the event cannot be routed.
var ErrInvalid = errors.New("realtime: invalid event")

// Validate checks that the event can be routed to a company and an inbox.
func (e Event) Validate() error {
	switch e.Type {
	case ConversationCreated, ConversationUpdated, MessageCreated, MessageUpdated:
		if e.ConversationID == uuid.Nil {
			return ErrInvalid
		}
	case InboxHealthChanged:
		if e.ConversationID != uuid.Nil || e.MessageID != nil {
			return ErrInvalid
		}
	case ConversationTyping:
		if e.ConversationID == uuid.Nil || e.MessageID != nil || (e.Actor != ActorAgent && e.Actor != ActorVisitor) {
			return ErrInvalid
		}
	case NotificationChanged, CallsChanged:
		if e.TenantID == uuid.Nil || e.UserID == uuid.Nil || e.ConversationID != uuid.Nil || e.MessageID != nil {
			return ErrInvalid
		}
		return nil
	case AttributesChanged, ViewsChanged, AIUsageChanged, KnowledgeChanged, DealsChanged:
		if e.TenantID == uuid.Nil || e.InboxID != uuid.Nil || e.ConversationID != uuid.Nil || e.MessageID != nil || e.UserID != uuid.Nil {
			return ErrInvalid
		}
		return nil
	default:
		return ErrInvalid
	}
	if e.TenantID == uuid.Nil || e.InboxID == uuid.Nil {
		return ErrInvalid
	}
	return nil
}

type wire struct {
	V              int        `json:"v"`
	Type           string     `json:"type"`
	InboxID        *uuid.UUID `json:"inbox_id,omitempty"`
	ConversationID *uuid.UUID `json:"conversation_id,omitempty"`
	MessageID      *uuid.UUID `json:"message_id,omitempty"`
	Seq            int64      `json:"seq,omitempty"`
	At             time.Time  `json:"at"`
	Actor          string     `json:"actor,omitempty"`
	Typing         *bool      `json:"typing,omitempty"`
}

// ClientJSON is the frame a client receives: the company is implicit in the connection.
func (e Event) ClientJSON() []byte {
	w := wire{V: Version, Type: e.Type, MessageID: e.MessageID, Seq: e.Seq, At: e.At}
	if e.Type == ConversationTyping {
		typing := e.Typing
		w.Actor, w.Typing = e.Actor, &typing
	}
	switch e.Type {
	case Resync, NotificationChanged, CallsChanged, AttributesChanged, ViewsChanged, AIUsageChanged, KnowledgeChanged, DealsChanged:
	case InboxHealthChanged:
		w.InboxID = &e.InboxID
	default:
		w.InboxID, w.ConversationID = &e.InboxID, &e.ConversationID
	}
	b, _ := json.Marshal(w) // cannot fail: plain fields
	return b
}

// VisitorJSON is the frame a widget visitor receives (spec 0028): the conversation, never the
// inbox nor the contact, which the visitor's connection already implies.
func (e Event) VisitorJSON() []byte {
	w := wire{V: Version, Type: e.Type, MessageID: e.MessageID, Seq: e.Seq, At: e.At}
	if e.Type == ConversationTyping {
		typing := e.Typing
		w.Actor, w.Typing = e.Actor, &typing
	}
	if e.Type != Resync {
		w.ConversationID = &e.ConversationID
	}
	b, _ := json.Marshal(w) // cannot fail: plain fields
	return b
}

// ForVisitor reports whether a widget visitor may receive e: changes of conversations and
// their messages, never a note, and "typing" only from agents.
func (e Event) ForVisitor() bool {
	if e.Internal {
		return false
	}
	switch e.Type {
	case ConversationCreated, ConversationUpdated, MessageCreated, MessageUpdated:
		return true
	case ConversationTyping:
		return e.Actor == ActorAgent
	}
	return false
}
