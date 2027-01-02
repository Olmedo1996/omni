// Package domain holds the rules of notifications (spec 0030): who hears about what, how one
// notice per person and conversation changes, the preferences and their defaults, and which
// browser push endpoints are accepted. It knows no storage, HTTP or provider.
package domain

import (
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
)

// Reason is why a person has a notice about a conversation (spec 0030 §5.1).
type Reason string

// Reasons.
const (
	ReasonAssigned        Reason = "assigned"
	ReasonNewMessage      Reason = "new_message"
	ReasonNewConversation Reason = "new_conversation"
	ReasonMention         Reason = "mention"
	// ReasonSLAMissed is a missed target of an SLA (spec 0034).
	ReasonSLAMissed Reason = "sla_missed"
	// ReasonReminder is a reminder whose time came (spec 0052).
	ReasonReminder Reason = "reminder"
	// ReasonOrderPaid is an order of the conversation paid (spec 0078), for its assignee.
	ReasonOrderPaid Reason = "order_paid"
)

// Reasons lists every reason, in the order the preferences show them.
var Reasons = []Reason{ReasonAssigned, ReasonNewMessage, ReasonNewConversation, ReasonMention, ReasonSLAMissed, ReasonReminder, ReasonOrderPaid}

// Valid reports whether r is a known reason.
func (r Reason) Valid() bool { return slices.Contains(Reasons, r) }

// Who caused an event.
const (
	ActorUser    = "user"
	ActorContact = "contact"
	ActorSystem  = "system"
)

// Notification is the notice of one person about one conversation. It never holds the text
// of a message (§5.13).
type Notification struct {
	ID, TenantID, UserID, ConversationID, InboxID uuid.UUID
	Reason                                        Reason
	Count                                         int32
	ActorType                                     string
	ActorID                                       *uuid.UUID
	LastEventID                                   uuid.UUID
	LastSeq                                       int64
	ReadAt                                        *time.Time
	UnreadSince                                   time.Time
	EmailedAt                                     *time.Time
	LastActivityAt                                time.Time
	CreatedAt                                     time.Time
}

// Read reports whether the notice is read.
func (n Notification) Read() bool { return n.ReadAt != nil }

// Change is one event that lands on the notice of a person (the upsert of §5.2).
type Change struct {
	TenantID, UserID, ConversationID, InboxID uuid.UUID
	Reason                                    Reason
	ActorType                                 string
	ActorID                                   *uuid.UUID
	// EventID is the message or conversation event; a repeated EventID changes nothing (§6).
	EventID uuid.UUID
	// Seq is the position of the message that caused it (0 when it was not a message).
	Seq int64
	At  time.Time
	// Read stores the notice already read: the person wants it by email or push but not in
	// the panel (§5.6).
	Read bool
}

// KeepsReason reports whether an unread notice with reason current keeps it when an event
// with reason next arrives: "assigned", "mention", "sla_missed", "reminder" and "order_paid" are
// not hidden by "new message" (§5.3, spec 0052 §5.6, spec 0078).
func KeepsReason(current, next Reason, unread bool) bool {
	if !unread || next != ReasonNewMessage {
		return false
	}
	return current == ReasonAssigned || current == ReasonMention || current == ReasonSLAMissed || current == ReasonReminder ||
		current == ReasonOrderPaid
}

// Media of a preference.
type Media struct {
	InApp, Email, Push bool
}

// Any reports whether at least one medium is on.
func (m Media) Any() bool { return m.InApp || m.Email || m.Push }

// Preferences are the media of each reason for one person in one company.
type Preferences map[Reason]Media

// DefaultPreferences are the media when a person never changed them (spec 0030 §8).
func DefaultPreferences() Preferences {
	return Preferences{
		ReasonAssigned:        {InApp: true, Email: true, Push: true},
		ReasonNewMessage:      {InApp: true, Email: false, Push: true},
		ReasonNewConversation: {},
		ReasonMention:         {InApp: true, Email: true, Push: true},
		ReasonSLAMissed:       {InApp: true, Email: true, Push: true},
		ReasonReminder:        {InApp: true, Email: true, Push: true},
		ReasonOrderPaid:       {InApp: true, Email: false, Push: true},
	}
}

// MergePreferences returns the defaults overlaid with the stored rows.
func MergePreferences(stored Preferences) Preferences {
	out := DefaultPreferences()
	for r, m := range stored {
		if r.Valid() {
			out[r] = m
		}
	}
	return out
}

// Sound modes.
const (
	SoundOff  = "off"
	SoundMine = "mine"
	SoundAll  = "all"
)

// Settings are the sound settings of a person in a company.
type Settings struct {
	SoundMode   string
	SoundAlways bool
}

// DefaultSettings are the settings when a person never changed them.
func DefaultSettings() Settings { return Settings{SoundMode: SoundMine} }

// ValidSoundMode reports whether m is a known sound mode.
func ValidSoundMode(m string) bool { return m == SoundOff || m == SoundMine || m == SoundAll }

// Limits.
const (
	// KeptDays and KeptPerPerson are the retention of §5.11.
	KeptDays      = 30
	KeptPerPerson = 300
	// MaxMentions is how many people one note may mention (§5.12).
	MaxMentions = 10
	// MaxSubscriptions is how many browsers a person may subscribe in a company (§5.9).
	MaxSubscriptions = 10
	// PageSize of the list.
	PageSize = 20
	// MaxCount is where the unread count stops counting.
	MaxCount = 1000
)

// Errors.
var (
	ErrNotFound            = errors.New("notifications: not found")
	ErrInvalidPreferences  = errors.New("notifications: invalid preferences")
	ErrInvalidEndpoint     = errors.New("notifications: invalid push endpoint")
	ErrPushNotConfigured   = errors.New("notifications: push not configured")
	ErrJobTenantMismatch   = errors.New("notifications: job of another company")
	ErrSubscriptionExpired = errors.New("notifications: push subscription expired")
)
