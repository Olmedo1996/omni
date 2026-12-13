package domain

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Limits of spec 0012.
const (
	MaxBodyLen            = 20000
	MaxClientMessageIDLen = 100
	MaxPageSize           = 100
)

// Direction of a message.
type Direction string

// The directions.
const (
	DirectionIncoming Direction = "incoming"
	DirectionOutgoing Direction = "outgoing"
)

// MessageKind says whether it is a message the contact sees or an internal note only agents see.
type MessageKind string

// The kinds.
const (
	KindMessage MessageKind = "message"
	KindNote    MessageKind = "note"
)

// Delivery is the state of an outgoing message at the provider.
type Delivery string

// The delivery states. None: notes and incoming messages. Unknown: the provider never
// confirmed (reserved for the reconciliation of later specs).
const (
	DeliveryNone      Delivery = "none"
	DeliveryPending   Delivery = "pending"
	DeliverySent      Delivery = "sent"
	DeliveryDelivered Delivery = "delivered"
	DeliveryRead      Delivery = "read"
	DeliveryFailed    Delivery = "failed"
	DeliveryUnknown   Delivery = "unknown"
)

// Rank orders the confirmed states; a state only moves to a higher rank (monotonic).
// Failed shares the rank of sent: it is only valid before the provider confirmed anything.
func (d Delivery) Rank() int {
	switch d {
	case DeliverySent, DeliveryFailed:
		return 1
	case DeliveryDelivered:
		return 2
	case DeliveryRead:
		return 3
	}
	return 0
}

// CanAdvance reports whether a message in state d may be moved to next by a provider report.
func (d Delivery) CanAdvance(next Delivery) bool {
	if next == DeliveryFailed {
		return d == DeliveryPending || d == DeliveryUnknown
	}
	return d.Rank() < next.Rank()
}

// Message is one entry of the conversation, ordered by Seq.
type Message struct {
	ID, ConversationID uuid.UUID
	Seq                int64
	Direction          Direction
	Kind               MessageKind
	Body               string
	SenderType         string // contact | user | system
	SenderID           *uuid.UUID
	ClientMessageID    *string
	ConnectionID       *uuid.UUID
	ProviderMessageID  *string
	Delivery           Delivery
	FailureCode        *string
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// Errors of messaging.
var (
	// ErrInvalidMessage: empty or too long body, bad kind or client id. Never says why with the content.
	ErrInvalidMessage = errors.New("conversations: invalid message")
	// ErrConversationResolved: agents answer active conversations; reopen first.
	ErrConversationResolved = errors.New("conversations: the conversation is resolved")
	// ErrPermanentDelivery: the provider will never accept this message; do not retry.
	ErrPermanentDelivery = errors.New("conversations: permanent delivery failure")
)

// ValidateBody checks the text of a message or note.
func ValidateBody(body string) error {
	if strings.TrimSpace(body) == "" || utf8.RuneCountInString(body) > MaxBodyLen {
		return ErrInvalidMessage
	}
	return nil
}

// ValidateClientID checks the idempotency key chosen by the composer.
func ValidateClientID(s string) error {
	if s == "" || len(s) > MaxClientMessageIDLen {
		return ErrInvalidMessage
	}
	return nil
}
