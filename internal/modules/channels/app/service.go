// Package app holds the use cases of channels: receiving webhooks and processing the
// receipts they leave.
package app

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/channels/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
)

// PolicyWebhook is the rate limit policy of a connection's webhooks.
const PolicyWebhook = "channels.webhook"

// Adapter is the port of one provider (ADR-0007): it verifies a webhook and turns it into
// normalised events. It makes no network call and touches no database. Errors that are
// not domain.ErrUnauthorized are treated as domain.ErrMalformed.
type Adapter interface {
	Key() string
	Receive(credentials map[string]string, header http.Header, body []byte, now time.Time) ([]domain.InboundEvent, error)
}

// Connection is what the receiver needs of a connection.
type Connection struct {
	ID, TenantID uuid.UUID
	Provider     string
	// ExternalID is the account id at the provider. An event addressed to another account
	// (InboundEvent.AccountRef) is dropped: the company comes from the token only.
	ExternalID string
	// ViaPreviousToken: the webhook used the previous token, still valid after a rotation
	// (spec 0023). Its receipts are marked so the diagnostics show it.
	ViaPreviousToken bool
}

// Resolver finds the active connection of a webhook token and its decrypted credentials
// (integrations, adapted by bootstrap). It returns domain.ErrUnknownWebhook when nothing
// matches and any other error when it cannot decrypt.
type Resolver interface {
	ResolveWebhookSecrets(ctx context.Context, token string) (Connection, map[string]string, error)
}

// TxRunner runs fn in a transaction of the company of ctx.
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}

// NewReceipt is a row to insert.
type NewReceipt struct {
	ID, ConnectionID uuid.UUID
	EventID          string
	Kind             domain.Kind
	Event            []byte
	Now              time.Time
	// ViaPreviousToken: received with the previous webhook token (spec 0023).
	ViaPreviousToken bool
}

// Receipt is a stored receipt.
type Receipt struct {
	ID, ConnectionID uuid.UUID
	Kind             domain.Kind
	Event            domain.InboundEvent
	Status           string
}

// Repository is the persistence of receipts, in the transaction of the context.
type Repository interface {
	// InsertReceipt returns false, and changes nothing, when the event was already received.
	InsertReceipt(ctx context.Context, r NewReceipt) (bool, error)
	// LockReceipt reads and locks a receipt (FOR UPDATE); domain.ErrUnknownWebhook-like
	// absence is reported as ErrNoReceipt.
	LockReceipt(ctx context.Context, id uuid.UUID) (Receipt, error)
	// TenantIDs lists every company (global transaction), for the retention job.
	TenantIDs(ctx context.Context) ([]uuid.UUID, error)
	// PurgeReceipts deletes up to batch finished receipts processed before the given time
	// in the company of ctx and returns how many.
	PurgeReceipts(ctx context.Context, before time.Time, batch int) (int64, error)
	FinishReceipt(ctx context.Context, id uuid.UUID, status, outcome string, now time.Time) error
	// ScrubReceipts gives the receipts of a provider message of the connection a new text and
	// drops their mail HTML (spec 0066 §4.5), in the transaction of ctx.
	ScrubReceipts(ctx context.Context, connection uuid.UUID, providerMessageID, text string) error
	// ReviewReceipts reads and holds the next limit receipts after after (from the first when
	// nil); SetReviewedReceipt stores the event the review changed (spec 0066 §4.6).
	ReviewReceipts(ctx context.Context, after *uuid.UUID, limit int) ([]StoredReceipt, error)
	SetReviewedReceipt(ctx context.Context, id uuid.UUID, event []byte) error
}

// Enqueuer inserts the job that processes a receipt, in the transaction of ctx.
type Enqueuer interface {
	EnqueueProcess(ctx context.Context, tenantID, receiptID uuid.UUID) error
}

// ResolveInput and Resolved are what channels needs of the contact module.
type (
	// ResolveInput is a sender seen by ingestion.
	ResolveInput struct {
		ConnectionID uuid.UUID
		ExternalID   string
		ProfileName  string
		MatchPhone   string
		// PhoneProved: the provider gives the phone its sender writes from (WhatsApp), so the
		// phone is proved (spec 0065).
		PhoneProved bool
		// MatchEmail is the sender's address of an email (spec 0035): it finds a contact
		// created by hand with that email.
		MatchEmail string
		// InboundAt is when the contact wrote (zero for delivery states). The contact
		// module keeps the latest one per identity: it opens the reply window (spec 0020).
		InboundAt time.Time
	}
	// Resolved is the contact of a sender; Blocked means the message is discarded.
	Resolved struct {
		ContactID uuid.UUID
		Blocked   bool
	}
)

// Contacts finds or creates the contact of a sender (module contacts, adapted by bootstrap).
type Contacts interface {
	ResolveByIdentity(ctx context.Context, in ResolveInput) (Resolved, error)
}

// Accepted is an event that passed ingestion: a known, not blocked contact. The next
// specs (conversations 0011, messaging 0012) implement Sink and run in the same
// transaction as the receipt, so the effect and its proof commit together.
type Accepted struct {
	ReceiptID, ConnectionID, ContactID uuid.UUID
	Event                              domain.InboundEvent
	// Age is how long ago the event happened, by the provider's clock.
	Age time.Duration
}

// Sink consumes accepted events. Optional until spec 0011.
type Sink interface {
	Accept(ctx context.Context, a Accepted) error
}

// CommentFilter is an optional part of a Sink: whether the inbox of a connection takes the
// public comments of its posts (spec 0061). A comment it does not take is dropped before its
// contact is looked up, so it leaves nothing behind.
type CommentFilter interface {
	TakesComments(ctx context.Context, connectionID uuid.UUID) (bool, error)
}

// Limiter spends one event of a policy for a value.
type Limiter interface {
	Allow(ctx context.Context, policy, value string) (bool, time.Duration)
}

// Deps are what the service needs. Sink and Limiter are optional.
type Deps struct {
	Resolver Resolver
	Tx       TxRunner
	Repo     Repository
	Enqueuer Enqueuer
	Contacts Contacts
	Sink     Sink
	Limiter  Limiter
	// Diagnostics (spec 0017); optional, the endpoints answer 503 without them.
	Auth    Authorizer
	Inboxes Inboxes
	Diag    DiagnosticsRepo
	Replays ReplayEnqueuer
	Clock   clock.Clock
	IDs     interface{ New() uuid.UUID }
	Logger  *slog.Logger
	// Tolerance of the webhook timestamp is the adapter's business; not here.
}

// Redactor hides sensitive data before a text is stored (spec 0066): in place, in the
// transaction of ctx, returning the kinds it found. An error means the text must not be stored.
type Redactor interface {
	Redact(ctx context.Context, plain []*string, html []*string) ([]string, error)
}

// Service is the channels use cases.
type Service struct {
	redactor Redactor
	d        Deps
	adapters map[string]Adapter
	pullers  map[string]Puller
	pull     *PullDeps
}

// NewService returns the service. Register adapters before serving.
func NewService(d Deps) *Service {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Service{d: d, adapters: map[string]Adapter{}, pullers: map[string]Puller{}}
}

// UseRedactor sets the rules that hide sensitive data in what the providers send, before the
// receipt is stored. Without one the text is stored as it comes.
func (s *Service) UseRedactor(r Redactor) { s.redactor = r }

// redact hides sensitive data in the text, the subject and the HTML of e, in place.
func (s *Service) redact(ctx context.Context, e *domain.InboundEvent) error {
	if s.redactor == nil {
		return nil
	}
	plain := []*string{&e.Text}
	var html []*string
	if e.Email != nil {
		plain = append(plain, &e.Email.Subject)
		html = append(html, &e.Email.HTML)
	}
	kinds, err := s.redactor.Redact(ctx, plain, html)
	if err != nil {
		return err
	}
	for _, k := range kinds {
		if !slices.Contains(e.Redacted, k) {
			e.Redacted = append(e.Redacted, k)
		}
	}
	return nil
}

// ScrubReceipts hides in the stored receipts what a person hid by hand in a message (spec 0066
// §4.5): the receipts of that provider message take its new text and lose the mail HTML. It runs
// in the transaction of ctx.
func (s *Service) ScrubReceipts(ctx context.Context, connection uuid.UUID, providerMessageID, text string) error {
	if providerMessageID == "" {
		return nil
	}
	return s.d.Repo.ScrubReceipts(ctx, connection, providerMessageID, text)
}

// RegisterAdapter adds the adapter of a provider. A duplicate key is an error.
func (s *Service) RegisterAdapter(a Adapter) error {
	if _, dup := s.adapters[a.Key()]; dup {
		return ErrDuplicateAdapter
	}
	s.adapters[a.Key()] = a
	return nil
}
