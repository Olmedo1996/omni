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
	// ErrHandshakeRefused: the provider's subscription check did not match (403).
	ErrHandshakeRefused = errors.New("channels: webhook handshake refused")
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
	// OutcomeUnknownMessage: a delivery state of a message omni never stored as sent,
	// after waiting NotYetWindow for it (spec 0020 §4).
	OutcomeUnknownMessage = "unknown_message"
	// OutcomeCommentsOff: a public comment for an inbox that does not take them (spec 0061).
	OutcomeCommentsOff = "comments_off"
)

// ErrNotYet is what a Sink returns when an event refers to something that is not stored
// yet, such as the delivery state of a message whose send has not recorded the provider
// id. Processing is tried again later, for NotYetWindow after the event happened.
var ErrNotYet = errors.New("channels: the event refers to something not stored yet")

// ErrOwnEcho is what a Sink returns for the echo of a message omni sent: the receipt is
// discarded as OutcomeOwnEcho.
var ErrOwnEcho = errors.New("channels: the echo of a message omni sent")

// EchoWait is how long an echo that names no message of omni waits for omni's send to store
// the provider id before it is taken as a message written outside omni (spec 0051 §5.4).
const EchoWait = 2 * time.Minute

// How long and how often an ErrNotYet event is tried again.
const (
	NotYetWindow = 10 * time.Minute
	NotYetRetry  = 30 * time.Second
)

// SnoozeError asks the job runner to try the receipt again after a while, without
// spending an attempt.
type SnoozeError struct{ After time.Duration }

func (e *SnoozeError) Error() string { return "channels: try the receipt again later" }

// Errors of diagnostics and replay (spec 0017).
var (
	// ErrInboxNotFound: the inbox does not exist for the company (or has no connection).
	ErrInboxNotFound = errors.New("channels: inbox not found")
	// ErrReceiptNotFound: the connection has no such receipt (also for another company's).
	ErrReceiptNotFound = errors.New("channels: receipt not found")
	// ErrReceiptNotReplayable: the receipt is not failed.
	ErrReceiptNotReplayable = errors.New("channels: receipt is not replayable")
	// ErrInvalidCursor: the pagination cursor is not one this API issued.
	ErrInvalidCursor = errors.New("channels: invalid cursor")
	// ErrInvalidFilter: the status filter is not a receipt state.
	ErrInvalidFilter = errors.New("channels: invalid status filter")
)

// Health of a connection, derived from its receipts (spec 0017 §4).
const (
	HealthWaiting = "waiting"
	HealthFailing = "failing"
	HealthBacklog = "backlog"
	HealthHealthy = "healthy"
)
