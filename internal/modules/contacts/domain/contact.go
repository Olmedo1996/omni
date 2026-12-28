package domain

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

const maxBlockReasonRunes = 500

// EventKind is a kind of entry in the history of a contact (table contact_events).
type EventKind string

// Kinds of history entries (spec 0007 §7).
const (
	EventCreated           EventKind = "created"
	EventUpdated           EventKind = "updated"
	EventBlocked           EventKind = "blocked"
	EventUnblocked         EventKind = "unblocked"
	EventDeleted           EventKind = "deleted"
	EventRestored          EventKind = "restored"
	EventRestoredByMessage EventKind = "restored_by_message"
	EventErased            EventKind = "erased"
	EventMerged            EventKind = "merged"   // spec 0037, on both contacts
	EventUnmerged          EventKind = "unmerged" // spec 0037, on both contacts
	// EventAttributesChanged: custom attribute values changed (spec 0038); Fields are the keys.
	EventAttributesChanged EventKind = "attributes_changed"
)

// Event is what a change writes to the history. Fields names the fields that changed
// (only for EventUpdated) and never holds their values: the history must not copy
// personal data.
type Event struct {
	Kind   EventKind
	Fields []string
}

// Contact is a customer's record in a company.
type Contact struct {
	ID, TenantID       uuid.UUID
	Name, Email, Phone *string
	Version            int
	BlockedAt          *time.Time
	BlockedBy          *uuid.UUID
	BlockReason        *string
	DeletedAt          *time.Time
	DeletedBy          *uuid.UUID
	ErasedAt           *time.Time
	// MergedIntoID is the contact this one was merged into (spec 0037); it is then deleted
	// and without email or phone.
	MergedIntoID *uuid.UUID
	MergedAt     *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
	// CustomAttributes are the custom attribute values, by key (spec 0038; never nil once read).
	CustomAttributes map[string]any
	// MarketingConsent is whether the contact accepts campaigns (spec 0059): unknown,
	// granted or revoked; MarketingConsentAt is when it last changed.
	MarketingConsent   string
	MarketingConsentAt *time.Time
	// ProvedPhone and ProvedEmail are the values a channel proved (spec 0065 §5.2); a mark
	// counts only while it equals the current value. ProvedBy says which channels proved them.
	ProvedPhone, ProvedEmail *string
	ProvedBy                 []string
}

// IsBlocked reports whether the contact's messages are discarded.
func (c Contact) IsBlocked() bool { return c.BlockedAt != nil }

// IsDeleted reports whether the contact is soft deleted (an erased one is deleted too).
func (c Contact) IsDeleted() bool { return c.DeletedAt != nil }

// IsErased reports whether the personal data was removed (irreversible).
func (c Contact) IsErased() bool { return c.ErasedAt != nil }

// IsMerged reports whether the contact was merged into another one (spec 0037).
func (c Contact) IsMerged() bool { return c.MergedIntoID != nil }

// Result is the outcome of a transition. When Changed is false nothing happened (the
// contact was already in that state): there is nothing to write, no new version and no
// history entry. Every transition is idempotent that way.
type Result struct {
	Contact Contact
	Changed bool
	Event   Event
}

func unchanged(c Contact) Result { return Result{Contact: c} }

// changed returns the contact one version up with its history entry. Callers modify a
// copy (Contact is passed by value) and assign pointers, never write through them.
func changed(c Contact, now time.Time, e Event) Result {
	c.Version++
	c.UpdatedAt = now
	return Result{Contact: c, Changed: true, Event: e}
}

// Update replaces name, email and phone with f (already normalised) if version is the
// one the caller saw. Only fields that really differ are reported.
func (c Contact) Update(f Fields, version int, now time.Time) (Result, error) {
	if c.IsErased() {
		return Result{}, ErrContactErased
	}
	if c.IsDeleted() {
		return Result{}, ErrContactDeleted
	}
	if version != c.Version {
		return Result{}, ErrVersionConflict
	}
	var names []string
	if !equalPtr(c.Name, f.Name) {
		names = append(names, "name")
	}
	if !equalPtr(c.Email, f.Email) {
		names = append(names, "email")
	}
	if !equalPtr(c.Phone, f.Phone) {
		names = append(names, "phone")
	}
	if len(names) == 0 {
		return unchanged(c), nil
	}
	c.Name, c.Email, c.Phone = f.Name, f.Email, f.Phone
	return changed(c, now, Event{Kind: EventUpdated, Fields: names}), nil
}

// Block marks the contact as blocked by who, with an optional reason (up to 500
// characters). Blocking a blocked contact changes nothing: the first block stays.
func (c Contact) Block(reason string, by uuid.UUID, now time.Time) (Result, error) {
	if c.IsErased() {
		return Result{}, ErrContactErased
	}
	if c.IsDeleted() {
		return Result{}, ErrContactDeleted
	}
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > maxBlockReasonRunes {
		return Result{}, &ValidationError{Fields: []FieldError{{Field: "reason", Code: CodeTooLong}}}
	}
	if c.IsBlocked() {
		return unchanged(c), nil
	}
	c.BlockedAt, c.BlockedBy, c.BlockReason = &now, &by, optional(reason)
	return changed(c, now, Event{Kind: EventBlocked}), nil
}

// Unblock clears the block (author, date and reason).
func (c Contact) Unblock(now time.Time) (Result, error) {
	if c.IsErased() {
		return Result{}, ErrContactErased
	}
	if c.IsDeleted() {
		return Result{}, ErrContactDeleted
	}
	if !c.IsBlocked() {
		return unchanged(c), nil
	}
	c.BlockedAt, c.BlockedBy, c.BlockReason = nil, nil, nil
	return changed(c, now, Event{Kind: EventUnblocked}), nil
}

// Delete soft deletes the contact: it keeps all its data. Deleting a deleted (or
// erased) contact changes nothing, it is not an error.
func (c Contact) Delete(by uuid.UUID, now time.Time) (Result, error) {
	if c.IsDeleted() {
		return unchanged(c), nil
	}
	c.DeletedAt, c.DeletedBy = &now, &by
	return changed(c, now, Event{Kind: EventDeleted}), nil
}

// Restore undoes a soft delete. An erased contact cannot be restored.
func (c Contact) Restore(now time.Time) (Result, error) {
	if c.IsErased() {
		return Result{}, ErrContactErased
	}
	if c.IsMerged() {
		return Result{}, ErrContactMerged
	}
	if !c.IsDeleted() {
		return unchanged(c), nil
	}
	c.DeletedAt, c.DeletedBy = nil, nil
	return changed(c, now, Event{Kind: EventRestored}), nil
}

// RestoreByMessage is what happens when a deleted contact writes again: it comes back,
// unless it is blocked (it stays deleted and the message is discarded) or erased (it
// has no identities, so it is never found). Anything else changes nothing.
func (c Contact) RestoreByMessage(now time.Time) (Result, error) {
	if !c.IsDeleted() || c.IsBlocked() || c.IsErased() || c.IsMerged() {
		return unchanged(c), nil
	}
	c.DeletedAt, c.DeletedBy = nil, nil
	return changed(c, now, Event{Kind: EventRestoredByMessage}), nil
}

// Erase removes the personal data (name, email, phone) and the block, and leaves the
// contact deleted for good (spec 0007 §5.9). The id stays. The caller also deletes the
// notes and identities in the same transaction. The history entry carries nothing.
func (c Contact) Erase(by uuid.UUID, now time.Time) (Result, error) {
	if c.IsErased() {
		return unchanged(c), nil
	}
	c.Name, c.Email, c.Phone = nil, nil, nil
	c.BlockedAt, c.BlockedBy, c.BlockReason = nil, nil, nil
	if !c.IsDeleted() {
		c.DeletedAt, c.DeletedBy = &now, &by
	}
	c.ErasedAt = &now
	return changed(c, now, Event{Kind: EventErased}), nil
}

func equalPtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
