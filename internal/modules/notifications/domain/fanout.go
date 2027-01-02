package domain

import (
	"time"

	"github.com/google/uuid"
)

// Event kinds a fan-out handles. They mirror the conversation timeline and messages.
const (
	EventCreated     = "created"
	EventAssigned    = "assigned"
	EventTransferred = "transferred"
	EventAutoAssign  = "auto_assigned"
	EventMessage     = "message"
	// EventSLAMissed is a target of an SLA missed (spec 0034).
	EventSLAMissed = "sla_missed"
	// EventReminder is a reminder whose time came (spec 0052): TargetID is its person.
	EventReminder = "reminder"
	// EventOrderPaid is an order of the conversation paid by its provider or by a person
	// (spec 0078).
	EventOrderPaid = "order_paid"
)

// Event is what happened in a conversation, as the fan-out job receives it.
type Event struct {
	Kind           string
	ConversationID uuid.UUID
	// EventID is the conversation event or the message.
	EventID   uuid.UUID
	ActorType string
	ActorID   *uuid.UUID
	// TargetID is who received the conversation (assigned, transferred, auto_assigned).
	TargetID *uuid.UUID
	// A message: its position, whether it is a note and who it mentions.
	Seq      int64
	Note     bool
	Mentions []uuid.UUID
	At       time.Time
}

// Conversation is what the fan-out needs to know about the conversation now.
type Conversation struct {
	ID, InboxID    uuid.UUID
	AssigneeID     *uuid.UUID
	ContactBlocked bool
	// LastIncomingSeq is the position of the last message of the contact (spec 0052).
	LastIncomingSeq int64
}

// Target is one person who may get a notice, before checking access and preferences.
type Target struct {
	UserID uuid.UUID
	Reason Reason
}

// Targets returns who hears about e (spec 0030 §4, §5.4, §5.5): never the person who caused
// it, and nothing about a blocked contact but mentions. members are the people of the inbox,
// used only for a new conversation without owner; for a missed SLA without owner they are the
// supervisors and administrators of the inbox (spec 0034 §15 P6).
func Targets(e Event, c Conversation, members []uuid.UUID) []Target {
	actor := uuid.Nil
	if e.ActorType == ActorUser && e.ActorID != nil {
		actor = *e.ActorID
	}
	var out []Target
	add := func(u uuid.UUID, r Reason) {
		if u == uuid.Nil || u == actor {
			return
		}
		for _, t := range out {
			if t.UserID == u {
				return
			}
		}
		out = append(out, Target{UserID: u, Reason: r})
	}
	switch e.Kind {
	case EventCreated:
		if c.AssigneeID != nil || c.ContactBlocked {
			return nil // the owner hears "assigned"; nobody hears about a blocked contact
		}
		for _, m := range members {
			add(m, ReasonNewConversation)
		}
	case EventAssigned, EventTransferred, EventAutoAssign:
		if e.TargetID != nil {
			add(*e.TargetID, ReasonAssigned)
		}
	case EventSLAMissed:
		if c.AssigneeID != nil {
			add(*c.AssigneeID, ReasonSLAMissed)
			return out
		}
		for _, m := range members {
			add(m, ReasonSLAMissed)
		}
	case EventReminder:
		if e.TargetID != nil {
			add(*e.TargetID, ReasonReminder) // a person may remind themselves: the actor is the system
		}
	case EventOrderPaid:
		if c.AssigneeID != nil {
			add(*c.AssigneeID, ReasonOrderPaid) // whoever marked it paid by hand knows already
		}
	case EventMessage:
		if e.ActorType == ActorSystem {
			return nil
		}
		if e.Note {
			for _, m := range e.Mentions {
				add(m, ReasonMention)
			}
			return out
		}
		if c.AssigneeID != nil && !c.ContactBlocked {
			add(*c.AssigneeID, ReasonNewMessage)
		}
	}
	return out
}
