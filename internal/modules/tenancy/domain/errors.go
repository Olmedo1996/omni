// Package domain holds the tenancy rules: roles and permissions, company settings,
// invitations, the invitation token and the installation code (spec 0004). No
// infrastructure imports.
package domain

import (
	"errors"
	"strings"
	"time"
)

// Errors of the tenancy use cases. The HTTP adapter maps each one to a status and code.
var (
	// ErrUnauthenticated means the request has no session (401).
	ErrUnauthenticated = errors.New("tenancy: unauthenticated")
	ErrNoActiveTenant  = errors.New("tenancy: no active tenant")
	// ErrActiveTenantChanged means the client expected another company than the session's
	// active one: another tab switched it (spec 0004 §4).
	ErrActiveTenantChanged    = errors.New("tenancy: active tenant changed")
	ErrForbidden              = errors.New("tenancy: forbidden")
	ErrNotFound               = errors.New("tenancy: not found")
	ErrLastAdmin              = errors.New("tenancy: last admin")
	// ErrMFAOtherCompanies: the member belongs to other companies, so an admin of one cannot
	// reset their two-step sign-in (spec 0036 §15 P6).
	ErrMFAOtherCompanies = errors.New("tenancy: member belongs to other companies")
	ErrVersionConflict        = errors.New("tenancy: version conflict")
	ErrAlreadyMember          = errors.New("tenancy: already a member")
	ErrInvitationPending      = errors.New("tenancy: invitation pending")
	ErrInvitationNotPending   = errors.New("tenancy: invitation not pending")
	ErrInvalidToken           = errors.New("tenancy: invalid invitation token")
	ErrEmailMismatch          = errors.New("tenancy: invitation email mismatch")
	ErrAccountExists          = errors.New("tenancy: account exists")
	ErrTenantCreationDisabled = errors.New("tenancy: tenant creation disabled")
	ErrEmailNotVerified       = errors.New("tenancy: email not verified")
	ErrInvalidSetupCode       = errors.New("tenancy: invalid setup code")
	ErrSetupDone              = errors.New("tenancy: setup done")
	// ErrBusy means too many password hashes are being computed (503).
	ErrBusy = errors.New("tenancy: too many password hashes in progress")
)

// Field error codes (problem+json errors[].code), the same as identity's.
const (
	CodeRequired        = "required"
	CodeTooLong         = "too_long"
	CodeInvalidEmail    = "invalid_email"
	CodeInvalidLocale   = "invalid_locale"
	CodeInvalidTimeZone = "invalid_time_zone"
	CodeInvalidRole     = "invalid_role"
)

// FieldError is one invalid field.
type FieldError struct {
	Field string
	Code  string
}

// ValidationError lists the invalid fields of a request (422).
type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = f.Field + ":" + f.Code
	}
	return "tenancy: invalid fields " + strings.Join(parts, ",")
}

// FieldErr builds a ValidationError of one field.
func FieldErr(field, code string) error {
	return &ValidationError{Fields: []FieldError{{Field: field, Code: code}}}
}

// Collect merges the validation errors of several checks; any other error is returned as
// is. nil when every check passed.
func Collect(errs ...error) error {
	var out ValidationError
	for _, err := range errs {
		if err == nil {
			continue
		}
		var ve *ValidationError
		if !errors.As(err, &ve) {
			return err
		}
		out.Fields = append(out.Fields, ve.Fields...)
	}
	if len(out.Fields) == 0 {
		return nil
	}
	return &out
}

// RateLimitedError means a rate limit policy rejected the request (429).
type RateLimitedError struct {
	RetryAfter time.Duration
}

func (e *RateLimitedError) Error() string { return "tenancy: rate limited" }
