// Package domain holds the contacts rules: normalising email and phone, the states of a
// contact (active, blocked, deleted, erased) as pure transitions, notes and the signed
// cursor of the lists (spec 0007). No infrastructure imports.
package domain

import (
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Errors of the contacts use cases. The HTTP adapter maps each one to a status and code.
var (
	ErrForbidden       = errors.New("contacts: forbidden")
	ErrNotFound        = errors.New("contacts: not found")
	ErrVersionConflict = errors.New("contacts: version conflict")
	// ErrContactDeleted means the action needs an active contact and this one is deleted
	// (409 contact_deleted): restore it first.
	ErrContactDeleted = errors.New("contacts: contact is deleted")
	// ErrContactErased means the contact had its personal data removed: it cannot be
	// edited, blocked or restored (409 contact_erased, 422 when blocking).
	ErrContactErased = errors.New("contacts: contact is erased")
	// ErrInvalidCursor is a cursor that is not ours, is for another company or order, or
	// was changed (422 invalid_cursor).
	ErrInvalidCursor = errors.New("contacts: invalid cursor")
	// ErrInvalidExternalID is an identity id that cannot be stored; ingest treats the
	// message as unprocessable.
	ErrInvalidExternalID = errors.New("contacts: invalid external id")
	// ErrConnectionNotInTenant means the connection of an identity is not a connection of
	// this company (the foreign key said no): an error of the caller, never a 500.
	ErrConnectionNotInTenant = errors.New("contacts: connection does not belong to the company")
	// ErrDuplicateEmail and ErrDuplicatePhone mean the unique index of the company refused
	// the write because another contact (deleted or not) has that value. The repository
	// returns them without the value: the PostgreSQL error carries it and must not be
	// logged. The use case finds who has it and answers with a DuplicateError.
	ErrDuplicateEmail = errors.New("contacts: email already used")
	ErrDuplicatePhone = errors.New("contacts: phone already used")
	// ErrConflictUnresolved means ResolveByIdentity lost a race twice and could not read
	// the winner. It should not happen; the caller retries the message.
	ErrConflictUnresolved = errors.New("contacts: could not resolve a conflict")
	// ErrContactMerged means the contact was merged into another one (409 contact_merged):
	// only undoing the merge brings it back (spec 0037).
	ErrContactMerged = errors.New("contacts: contact was merged")
	// ErrSameContact is a merge of a contact with itself (422 same_contact).
	ErrSameContact = errors.New("contacts: cannot merge a contact with itself")
	// ErrMergeNotUndoable is an undo of a merge that is older than 7 days, was already
	// undone, or whose contacts changed state since (409 merge_not_undoable).
	ErrMergeNotUndoable = errors.New("contacts: merge cannot be undone")
)

// OpenConversationError means both contacts have an active conversation in the same inbox,
// and a contact may have only one there (409 merge_open_conversation). InboxIDs are those
// inboxes.
type OpenConversationError struct{ InboxIDs []uuid.UUID }

func (e *OpenConversationError) Error() string {
	return "contacts: both contacts have an active conversation in the same inbox"
}

// DuplicateError says another contact already has the email or phone. ExistingID is the
// contact, set only when it is not deleted (a deleted one is not visible to the caller).
type DuplicateError struct {
	ExistingID uuid.UUID
	Deleted    bool
}

func (e *DuplicateError) Error() string {
	if e.Deleted {
		return "contacts: a deleted contact has that email or phone"
	}
	return "contacts: another contact has that email or phone"
}

// Field error codes (problem+json errors[].code).
const (
	CodeRequired          = "required"
	CodeTooLong           = "too_long"
	CodeTooShort          = "too_short"
	CodeInvalidEmail      = "invalid_email"
	CodeInvalidPhone      = "invalid_phone"
	CodeInvalidCharacters = "invalid_characters"
	CodeInvalid           = "invalid"
)

// FieldError is one invalid field. It is an error so the normalising functions can
// return it as a plain error.
type FieldError struct {
	Field string
	Code  string
}

func (e FieldError) Error() string { return e.Field + ": " + e.Code }

// ValidationError lists the invalid fields of a request (422).
type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = f.Error()
	}
	return "contacts: invalid " + strings.Join(parts, ", ")
}

// validation turns the field errors among errs into one *ValidationError, or nil if
// there is none. Errors that are not FieldErrors are ignored (the callers pass only
// FieldErrors or nil).
func validation(errs ...error) error {
	var fields []FieldError
	for _, err := range errs {
		var fe FieldError
		if errors.As(err, &fe) {
			fields = append(fields, fe)
		}
	}
	if len(fields) == 0 {
		return nil
	}
	return &ValidationError{Fields: fields}
}

// RateLimitedError is returned when a person creates contacts or notes too fast.
type RateLimitedError struct{ RetryAfter time.Duration }

func (e *RateLimitedError) Error() string { return "contacts: rate limited" }
