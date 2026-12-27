package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Errors of editing and deleting a message (spec 0055 §7).
var (
	// ErrEditUnsupported: the channel does not edit, or the message is not one that can be
	// edited (not the person's own text, a template, files, a deleted message).
	ErrEditUnsupported = errors.New("conversations: the message cannot be edited")
	// ErrEditExpired: the channel's time to edit has passed.
	ErrEditExpired = errors.New("conversations: the time to edit the message has passed")
	// ErrDeleteUnsupported: the channel does not delete, or the message is the contact's.
	ErrDeleteUnsupported = errors.New("conversations: the message cannot be deleted")
	// ErrDeleteExpired: the channel's time to delete has passed.
	ErrDeleteExpired = errors.New("conversations: the time to delete the message has passed")
	// ErrMessagePending: the message is still on its way to the channel.
	ErrMessagePending = errors.New("conversations: the message is still being sent")
	// ErrNotAuthor: only the author edits; the author or an administrator deletes.
	ErrNotAuthor = errors.New("conversations: only the author may change the message")
)

// ChangeCaps are what a channel lets the company do to a message it already sent (spec
// 0055 §5): Edit and Delete it at the provider, within Window of sending it (0: no limit).
// Local channels (the web widget) change it only in omni, which the visitor sees.
type ChangeCaps struct {
	Edit, Delete bool
	Window       time.Duration
	Local        bool
}

// ChangeAction is what reaching the provider takes for an edit or a deletion.
type ChangeAction int

// The actions.
const (
	// ChangeLocal: only omni changes (a note, the web widget, a message that never arrived).
	ChangeLocal ChangeAction = iota
	// ChangeProvider: the provider changes it first; omni follows when it accepts.
	ChangeProvider
)

// Deleted reports whether the message was taken back (by the team or the contact).
func (m Message) Deleted() bool { return m.DeletedAt != nil }

func (m Message) authoredBy(user uuid.UUID) bool {
	return m.SenderType == ActorUser && m.SenderID != nil && *m.SenderID == user && user != uuid.Nil
}

// CanEdit says whether user may edit m now, and whether the provider must take the edit.
// A note is its author's to edit forever; a message to the contact only in a channel that
// edits, while its window lasts, and only plain text the person wrote, once it arrived.
func CanEdit(m Message, user uuid.UUID, caps ChangeCaps, now time.Time) (ChangeAction, error) {
	if m.Deleted() || m.Direction != DirectionOutgoing {
		return 0, ErrEditUnsupported
	}
	if !m.authoredBy(user) {
		return 0, ErrNotAuthor
	}
	if m.Kind == KindNote {
		return ChangeLocal, nil
	}
	if !caps.Edit || (m.ContentType != "" && m.ContentType != ContentText) || m.TemplateName != nil || len(m.Attachments) > 0 || m.Options != nil {
		return 0, ErrEditUnsupported
	}
	if caps.Window > 0 && now.Sub(m.CreatedAt) > caps.Window {
		return 0, ErrEditExpired
	}
	switch m.Delivery {
	case DeliveryPending, DeliveryUnknown:
		return 0, ErrMessagePending
	case DeliveryFailed:
		return 0, ErrEditUnsupported // the contact never got it: send a new one
	}
	if caps.Local {
		return ChangeLocal, nil
	}
	return ChangeProvider, nil
}

// CanDelete says whether user (admin: an administrator) may delete m now, and whether the
// provider must delete it too. The contact's messages are never deleted from omni; a
// message that failed to arrive is only removed from omni.
func CanDelete(m Message, user uuid.UUID, admin bool, caps ChangeCaps, now time.Time) (ChangeAction, error) {
	if m.Direction != DirectionOutgoing {
		return 0, ErrDeleteUnsupported
	}
	if !admin && !m.authoredBy(user) {
		return 0, ErrNotAuthor
	}
	if m.Kind == KindNote {
		return ChangeLocal, nil
	}
	if !caps.Delete {
		return 0, ErrDeleteUnsupported
	}
	switch m.Delivery {
	case DeliveryPending, DeliveryUnknown:
		return 0, ErrMessagePending
	case DeliveryFailed:
		return ChangeLocal, nil
	}
	if caps.Window > 0 && now.Sub(m.CreatedAt) > caps.Window {
		return 0, ErrDeleteExpired
	}
	if caps.Local {
		return ChangeLocal, nil
	}
	return ChangeProvider, nil
}

// Version is an earlier text of a message (spec 0055 §8). Retracted marks the text the
// contact took back, which only administrators see.
type Version struct {
	ID        uuid.UUID
	Body      string
	Format    BodyFormat
	Retracted bool
	CreatedAt time.Time
}
