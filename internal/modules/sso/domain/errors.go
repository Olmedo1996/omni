package domain

import (
	"errors"
	"fmt"
)

// Errors of the sso use cases. The HTTP adapter maps each one to a status and code.
var (
	ErrNotFound        = errors.New("sso: not found")
	ErrVersionConflict = errors.New("sso: version conflict")
	// ErrTooManyProviders: the company has MaxProvidersPerTenant already.
	ErrTooManyProviders = errors.New("sso: too many providers")
	// ErrIssuerLocked: people are linked to the provider, so its issuer cannot change.
	ErrIssuerLocked = errors.New("sso: issuer locked")
	// ErrProviderInUse: people are linked to the provider: disable it instead.
	ErrProviderInUse = errors.New("sso: provider in use")
	// ErrNotTested: a provider becomes active only after a successful test login.
	ErrNotTested = errors.New("sso: provider not tested")
	// ErrWouldLockOut: the change would leave an "SSO only" company without a way in.
	ErrWouldLockOut = errors.New("sso: would lock out")
	// ErrMFARequiredForAdmin: whoever requires two-step sign-in must have it on, or be
	// signed in by the company's provider (spec 0036).
	ErrMFARequiredForAdmin = errors.New("sso: requiring two-step sign-in needs it on")
	// ErrSSOOnlyNeedsSSOSession: whoever turns on "SSO only" must be signed in by it.
	ErrSSOOnlyNeedsSSOSession = errors.New("sso: turning on sso only needs an sso session")
	// ErrDomainTaken: another company verified the domain.
	ErrDomainTaken = errors.New("sso: domain verified by another company")
	// ErrDomainNotVerified: the TXT record was not found.
	ErrDomainNotVerified = errors.New("sso: verification record not found")
	// ErrDuplicate: the name or domain is already in the company.
	ErrDuplicate = errors.New("sso: duplicate")
	// ErrDisabled: SSO is turned off in this installation (SSO_ENABLED=false).
	ErrDisabled = errors.New("sso: disabled")
	// ErrKeyringMissing: credentials cannot be sealed (no CREDENTIALS_KEYS).
	ErrKeyringMissing = errors.New("sso: credentials keyring not configured")
)

// LoginError is why a login through a provider failed. Its Code goes to the web in
// /login?error=… and never says whether an email exists (spec 0022 §7).
type LoginError struct {
	Code string
	// Reason is for logs and metrics only: never shown, never with token contents.
	Reason string
	Err    error
}

func (e *LoginError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("sso: login %s (%s): %v", e.Code, e.Reason, e.Err)
	}
	return fmt.Sprintf("sso: login %s (%s)", e.Code, e.Reason)
}

func (e *LoginError) Unwrap() error { return e.Err }

// Login error codes.
const (
	LoginFailed              = "sso_failed"
	LoginAccountLinkRequired = "account_link_required"
	LoginNotProvisioned      = "not_provisioned"
	LoginProviderUnavailable = "provider_unavailable"
	LoginLinkTaken           = "link_taken"
)

// Failed is a LoginError with code sso_failed.
func Failed(reason string, err error) *LoginError {
	return &LoginError{Code: LoginFailed, Reason: reason, Err: err}
}

// Field error codes (problem+json errors[].code).
const (
	CodeRequired             = "required"
	CodeTooLong              = "too_long"
	CodeInvalid              = "invalid"
	CodeInvalidURL           = "invalid_url"
	CodeHTTPSRequired        = "https_required"
	CodeMultiTenantDirectory = "multi_tenant_directory"
	CodePublicDomain         = "public_domain"
	CodeInvalidDomain        = "invalid_domain"
	CodeInvalidEmail         = "invalid_email"
	CodeOutOfRange           = "out_of_range"
	CodeInvalidRole          = "invalid_role"
)

// FieldError is one invalid field.
type FieldError struct {
	Field string
	Code  string
}

func (e *FieldError) Error() string { return "sso: invalid " + e.Field + ": " + e.Code }

// FieldErr returns a *FieldError.
func FieldErr(field, code string) error { return &FieldError{Field: field, Code: code} }

// ValidationError lists invalid fields (422).
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string { return "sso: validation failed" }

// Collect joins the field errors of errs (nils skipped) into a *ValidationError, or nil.
func Collect(errs ...error) error {
	var out []FieldError
	for _, err := range errs {
		var fe *FieldError
		var ve *ValidationError
		switch {
		case err == nil:
		case errors.As(err, &fe):
			out = append(out, *fe)
		case errors.As(err, &ve):
			out = append(out, ve.Fields...)
		default:
			return err
		}
	}
	if len(out) == 0 {
		return nil
	}
	return &ValidationError{Fields: out}
}

// RateLimitedError is a 429 with its wait.
type RateLimitedError struct{ RetryAfter int }

func (e *RateLimitedError) Error() string { return "sso: rate limited" }
