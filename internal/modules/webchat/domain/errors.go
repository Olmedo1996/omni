package domain

import (
	"errors"
	"strings"
)

// Codes of a field error.
const (
	CodeInvalid  = "invalid"
	CodeTooLong  = "too_long"
	CodeRequired = "required"
)

// Errors of the widget. The public API turns each into one stable code (spec 0028 §7).
var (
	// ErrNotFound: no such widget, visitor or conversation for the company.
	ErrNotFound = errors.New("webchat: not found")
	// ErrBadKey: the public key or the visitor token is malformed or unknown.
	ErrBadKey = errors.New("webchat: unknown key")
	// ErrOriginNotAllowed: the page is not one of the sites of the widget.
	ErrOriginNotAllowed = errors.New("webchat: origin not allowed")
	// ErrDisabled: the inbox is archived or the connection is disconnected.
	ErrDisabled = errors.New("webchat: widget disabled")
	// ErrIdentityRequired: the widget requires a verified identity and has none valid.
	ErrIdentityRequired = errors.New("webchat: identity required")
	// ErrConversationResolved: the visitor ended the conversation and may not write to it.
	ErrConversationResolved = errors.New("webchat: conversation resolved")
	// ErrEndDisabled: the widget does not let the visitor end the conversation.
	ErrEndDisabled = errors.New("webchat: ending conversations is off")
	// ErrVersionConflict: the settings changed since they were read.
	ErrVersionConflict = errors.New("webchat: version conflict")
	// ErrAttachmentsDisabled: the widget does not let visitors attach files (spec 0029).
	ErrAttachmentsDisabled = errors.New("webchat: attachments disabled")
	// ErrAttachmentNotAvailable: a file of the message is not a ready upload of this visitor.
	ErrAttachmentNotAvailable = errors.New("webchat: attachment not available")
	// ErrSurveyClosed: the satisfaction survey no longer takes answers (spec 0079).
	ErrSurveyClosed = errors.New("webchat: survey closed")
	// ErrJobTenantMismatch: the company of a job's metadata is not the one of its args.
	ErrJobTenantMismatch = errors.New("webchat: job tenant does not match its args")
)

// FieldError is one invalid field.
type FieldError struct {
	Field string
	Code  string
}

// ValidationError lists the invalid fields of a request (422).
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = f.Field + ": " + f.Code
	}
	return "webchat: invalid " + strings.Join(parts, ", ")
}
