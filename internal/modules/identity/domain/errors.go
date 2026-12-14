package domain

import (
	"errors"
	"strings"
	"time"
)

// Errors of the identity use cases. The HTTP adapter maps each one to a status and code.
var (
	ErrUserNotFound       = errors.New("identity: user not found")
	ErrInvalidCredentials = errors.New("identity: invalid credentials")
	ErrEmailNotVerified   = errors.New("identity: email not verified")
	ErrInvalidToken       = errors.New("identity: invalid token")
	ErrSignupDisabled     = errors.New("identity: sign-up disabled")
	ErrSessionNotFound    = errors.New("identity: session not found")
	// ErrAccountExists means an account with that email exists and cannot be created or
	// claimed (spec 0004: /setup and accepting an invitation as a new account).
	ErrAccountExists = errors.New("identity: account exists")
	// ErrSSORequired: the email's domain belongs to a company that signs its people in
	// with its own provider (spec 0022): sign-up is refused, they use "Sign in with SSO".
	ErrSSORequired = errors.New("identity: company sign-in required")
	// ErrIdentityTaken: the provider's account is linked to another user, or this user
	// is already linked to that provider (spec 0022).
	ErrIdentityTaken = errors.New("identity: provider account already linked")
	// ErrBusy means too many password hashes are being computed: answer 503.
	ErrBusy = errors.New("identity: too many password hashes in progress")
)

// Field error codes (problem+json errors[].code).
const (
	CodeRequired            = "required"
	CodeTooLong             = "too_long"
	CodeInvalidEmail        = "invalid_email"
	CodeInvalidLocale       = "invalid_locale"
	CodeInvalidTimeZone     = "invalid_time_zone"
	CodePasswordTooShort    = "password_too_short"
	CodePasswordTooLong     = "password_too_long"
	CodePasswordTooCommon   = "password_too_common"
	CodePasswordEqualsEmail = "password_equals_email"
	CodeInvalidPassword     = "invalid_password"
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
	return "identity: invalid fields " + strings.Join(parts, ",")
}

func fieldErr(field, code string) *ValidationError {
	return &ValidationError{Fields: []FieldError{{Field: field, Code: code}}}
}

// FieldErr builds a ValidationError of one field.
func FieldErr(field, code string) error { return fieldErr(field, code) }

// Collect merges the validation errors of several checks into one; any other error
// is returned as is. nil when every check passed.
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

func (e *RateLimitedError) Error() string { return "identity: rate limited" }
