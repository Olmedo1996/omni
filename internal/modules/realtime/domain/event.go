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
}

// ClientJSON is the frame a client receives: the company is implicit in the connection.
func (e Event) ClientJSON() []byte {
	w := wire{V: Version, Type: e.Type, MessageID: e.MessageID, Seq: e.Seq, At: e.At}
	switch e.Type {
	case Resync:
	case InboxHealthChanged:
		w.InboxID = &e.InboxID
	default:
		w.InboxID, w.ConversationID = &e.InboxID, &e.ConversationID
	}
	b, _ := json.Marshal(w) // cannot fail: plain fields
	return b
}
