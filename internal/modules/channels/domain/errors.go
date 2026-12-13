package domain

import (
	"errors"
	"time"
)

// Errors of receiving and processing webhooks.
var (
	// ErrUnknownWebhook: the token or the provider in the URL match no active connection.
	// A malformed token, a disconnected connection and another company's token all look
	// alike, so the caller cannot probe.
	ErrUnknownWebhook = errors.New("channels: unknown webhook")
	// ErrUnauthorized: the signature is missing, wrong or out of the time window.
	ErrUnauthorized = errors.New("channels: webhook not authorised")
	// ErrMalformed: the body is not a valid webhook of the provider.
	ErrMalformed = errors.New("channels: malformed webhook")
	// ErrUnavailable: a dependency failed (the connection's secrets, the database). The
	// provider must retry.
	ErrUnavailable = errors.New("channels: webhook receiver unavailable")
	// ErrJobTenantMismatch: the company of a job's metadata is not the one of its args.
	ErrJobTenantMismatch = errors.New("channels: job tenant does not match its args")
)

// RateLimitedError says a connection sent more webhooks than its policy allows.
type RateLimitedError struct{ RetryAfter time.Duration }

func (e *RateLimitedError) Error() string { return "channels: webhook rate limit exceeded" }

// Receipt states and outcomes.
const (
	ReceiptPending   = "pending"
	ReceiptProcessed = "processed"
	ReceiptDiscarded = "discarded"
	ReceiptFailed    = "failed"

	OutcomeAccepted       = "accepted"
	OutcomeContactBlocked = "contact_blocked"
	OutcomeOwnEcho        = "own_echo"
	OutcomeUnsupported    = "unsupported_kind"
	OutcomeRetriesOut     = "retries_exhausted"
)
