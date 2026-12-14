package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Status of a connection. A connection is never deleted: disconnecting it keeps the row
// (its id is referenced by other tables) and frees the account.
type Status string

// The states of a connection.
const (
	StatusActive       Status = "active"
	StatusDisconnected Status = "disconnected"
)

// Connection is one account of a provider connected for a company. It carries no secret.
type Connection struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	Provider       string
	ExternalID     string
	Status         Status
	Config         map[string]string
	CredentialsSet bool
	ConnectedAt    *time.Time
	DisconnectedAt *time.Time
	CreatedAt      time.Time
	// CredentialsState says whether the provider still accepts the credentials (spec 0020).
	CredentialsState CredentialsState
	// CredentialsVersion grows with every change of the credentials.
	CredentialsVersion int32
	// Webhook is the last registration of the webhook at the provider, for providers that
	// register it themselves (spec 0021). Pending for the rest.
	Webhook WebhookRegistration
	// ViaPreviousToken: the webhook that found the connection used the previous token,
	// still valid after a rotation (spec 0023 §4). Set only by the webhook lookup.
	ViaPreviousToken bool
	// HasPreviousToken: a previous token is still in its grace period. Set only by the
	// webhook lookup, so the first webhook with the new token can end it.
	HasPreviousToken bool
}

// WebhookState is whether omni registered the webhook at the provider (spec 0021).
type WebhookState string

// The states of the webhook registration.
const (
	// WebhookPending: not tried yet with the current credentials and token.
	WebhookPending    WebhookState = "pending"
	WebhookRegistered WebhookState = "registered"
	WebhookFailed     WebhookState = "failed"
)

// Codes of a failed registration. They are fixed words, never the provider's text.
const (
	WebhookURLRejected         = "url_rejected"
	WebhookCredentialsRejected = "credentials_rejected"
	WebhookUnavailable         = "unavailable"
)

// WebhookRegistration is the result of the last attempt to register the webhook.
type WebhookRegistration struct {
	State WebhookState
	// Code says why it failed (Failed only).
	Code string
	// At is when it was tried (nil while pending).
	At *time.Time
}

// CredentialsState is whether the provider accepted the credentials when last used.
type CredentialsState string

// The states of the credentials of a connection.
const (
	CredentialsOK      CredentialsState = "ok"
	CredentialsInvalid CredentialsState = "invalid"
)

// Active reports whether the connection is receiving and sending messages.
func (c Connection) Active() bool { return c.Status == StatusActive }

// ErrAccountInUse means the account is already connected. See AccountInUseError.
var ErrAccountInUse = errors.New("integrations: the account is already connected")

// AccountInUseError carries who holds the account: ConnectionID is set when it is a
// connection of the same company (so the person can be pointed to it) and is the zero
// value when it belongs to another company, which must not be revealed.
type AccountInUseError struct{ ConnectionID uuid.UUID }

func (e *AccountInUseError) Error() string { return ErrAccountInUse.Error() }

// Unwrap lets errors.Is(err, ErrAccountInUse) match.
func (e *AccountInUseError) Unwrap() error { return ErrAccountInUse }

// More errors of the connection use cases.
var (
	// ErrUnknownProvider means no provider is registered with that key.
	ErrUnknownProvider = errors.New("integrations: unknown provider")
	// ErrExternalIDMismatch means a reconnection tried another account than the one the
	// connection had: reconnecting never changes the account (spec 0008 decision 4).
	ErrExternalIDMismatch = errors.New("integrations: the account is not the one of the connection")
	// ErrNotDisconnected means a reconnection was asked for a connection that is active.
	ErrNotDisconnected = errors.New("integrations: the connection is not disconnected")
	// ErrNotActive means a change that needs an active connection found it disconnected.
	ErrNotActive = errors.New("integrations: the connection is not active")
)

// Details is a connection with what only an administrator sees: the configuration
// (never secrets) and the webhook URL. WebhookURL is empty when the connection is
// disconnected or its token cannot be decrypted.
type Details struct {
	Connection
	WebhookURL string
	// VerifyToken is the token of WebhookURL when the provider checks the URL with one
	// (Capabilities.WebhookVerification); the administrator types it at the provider.
	VerifyToken string
}
