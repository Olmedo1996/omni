package domain

import (
	"errors"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// ReactionActor is who a reaction speaks for (spec 0045 §5).
type ReactionActor string

// The actors of a reaction.
const (
	// ReactionContact is the contact's, from its app or the web widget.
	ReactionContact ReactionActor = "contact"
	// ReactionBusiness is the company's, on a message of a channel that carries
	// reactions: one per message, sent to the contact.
	ReactionBusiness ReactionActor = "business"
	// ReactionUser is one person's of the team, on a note or a message of a channel
	// without reactions: seen only in the panel.
	ReactionUser ReactionActor = "user"
)

// ReactionDelivery is the state of sending the company's reaction.
type ReactionDelivery string

// The states of sending a reaction.
const (
	ReactionPending ReactionDelivery = "pending"
	ReactionSent    ReactionDelivery = "sent"
	ReactionFailed  ReactionDelivery = "failed"
)

// MaxReactionBytes bounds a reaction (spec 0045 §5.1).
const MaxReactionBytes = 32

// MaxReactionAge is how old a WhatsApp message can be to take a reaction.
const MaxReactionAge = 30 * 24 * time.Hour

// QuickReactions are the reactions the panel and the widget offer (spec 0045 §15.2);
// Telegram accepts all of them.
var QuickReactions = []string{"👍", "❤️", "🔥", "🎉", "😢", "🙏"}

// Reaction is one emoji on a message.
type Reaction struct {
	MessageID uuid.UUID
	Actor     ReactionActor
	// UserID is who of the team put it (business, user); nil for the contact's or once
	// the person is gone.
	UserID    *uuid.UUID
	Emoji     string
	ReactedAt time.Time
	// Delivery is the state of the company's reaction on a channel that sends it; ""
	// for the others.
	Delivery    ReactionDelivery
	FailureCode string
}

// Reasons a message cannot take the company's reaction now.
const (
	ReactionWindowClosed = "window_closed"
	ReactionTooOld       = "too_old"
	ReactionNotSent      = "not_sent"
	// ReactionOwnMessage: the company reacts only to the contact's messages.
	ReactionOwnMessage = "own_message"
)

// ReactionUnavailableError says why a message cannot take a reaction now (422).
type ReactionUnavailableError struct{ Reason string }

func (e *ReactionUnavailableError) Error() string {
	return "conversations: the message cannot take a reaction: " + e.Reason
}

// Errors of reactions.
var (
	// ErrInvalidReaction: the text is not one emoji.
	ErrInvalidReaction = errors.New("conversations: a reaction is one emoji")
	// ErrUnknownReaction: no stored reaction has that provider id.
	ErrUnknownReaction = errors.New("conversations: no reaction with that provider id")
)

// ValidReaction reports whether s is a single emoji: one pictograph with its variation
// selector, skin tone, keycap or tag sequence, a flag (two regional indicators), or
// several of them joined with zero width joiners. The empty text removes a reaction and
// is valid too.
func ValidReaction(s string) bool {
	if s == "" {
		return true
	}
	if len(s) > MaxReactionBytes || !utf8.ValidString(s) {
		return false
	}
	rs := []rune(s)
	i := 0
	for {
		n, ok := emojiElement(rs[i:])
		if !ok {
			return false
		}
		i += n
		if i == len(rs) {
			return true
		}
		if rs[i] != zwj || i+1 == len(rs) {
			return false
		}
		i++
	}
}

const (
	zwj         = '\u200d'
	vs16        = '\ufe0f'
	vs15        = '\ufe0e'
	keycap      = '\u20e3'
	tagCancel   = '\U000E007F'
	blackFlag   = '\U0001F3F4'
	riFirst     = '\U0001F1E6'
	riLast      = '\U0001F1FF'
	toneFirst   = '\U0001F3FB'
	toneLast    = '\U0001F3FF'
	tagFirst    = '\U000E0020'
	tagLast     = '\U000E007E'
	maxTagRunes = 7
)

// emojiElement reads one element (no joiner) at the start of rs and returns its length.
func emojiElement(rs []rune) (int, bool) {
	if len(rs) == 0 {
		return 0, false
	}
	r := rs[0]
	switch {
	case r >= riFirst && r <= riLast:
		if len(rs) >= 2 && rs[1] >= riFirst && rs[1] <= riLast {
			return 2, true
		}
		return 0, false
	case (r >= '0' && r <= '9') || r == '#' || r == '*':
		n := 1
		if n < len(rs) && rs[n] == vs16 {
			n++
		}
		if n < len(rs) && rs[n] == keycap {
			return n + 1, true
		}
		return 0, false
	case !pictograph(r):
		return 0, false
	}
	n := 1
	if n < len(rs) && (rs[n] == vs16 || rs[n] == vs15) {
		n++
	}
	if n < len(rs) && rs[n] >= toneFirst && rs[n] <= toneLast {
		n++
	}
	if r == blackFlag && n < len(rs) && rs[n] >= tagFirst && rs[n] <= tagLast {
		tags := 0
		for n < len(rs) && rs[n] >= tagFirst && rs[n] <= tagLast {
			n++
			tags++
		}
		if tags > maxTagRunes || n == len(rs) || rs[n] != tagCancel {
			return 0, false
		}
		n++
	}
	return n, true
}

// pictograph reports whether r is in a block of emoji pictographs or symbols that take
// an emoji presentation.
func pictograph(r rune) bool {
	switch {
	case r >= 0x1F000 && r <= 0x1FAFF && (r < riFirst || r > riLast) && (r < toneFirst || r > toneLast):
		return true
	case r >= 0x2600 && r <= 0x27BF, r >= 0x2300 && r <= 0x23FF, r >= 0x2B00 && r <= 0x2BFF,
		r >= 0x2190 && r <= 0x21FF, r >= 0x25A0 && r <= 0x25FF, r >= 0x2934 && r <= 0x2935:
		return true
	case r == 0x00A9, r == 0x00AE, r == 0x203C, r == 0x2049, r == 0x2122, r == 0x2139,
		r == 0x3030, r == 0x303D, r == 0x3297, r == 0x3299:
		return true
	}
	return false
}
