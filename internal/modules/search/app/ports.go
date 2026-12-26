// Package app holds the use cases of search (spec 0032): one query per kind of result,
// bounded to the company and the inboxes the person may see, with a time limit.
package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/search/domain"
)

// Actor is the person who searches.
type Actor struct {
	TenantID, UserID uuid.UUID
	Admin            bool
	// Scope is the conversation scope of the person's custom role (spec 0056): "", "all",
	// "unassigned_and_own" or "participating".
	Scope string
}

// Scope narrows the conversations of a search to what the person's role sees (spec 0056 §5).
type Scope struct {
	Kind string
	User uuid.UUID
	// WroteIn are the conversations where User wrote; only searches of conversations with the
	// scope "participating" fill it.
	WroteIn []uuid.UUID
}

// ScopeOf is the scope of the person who searches.
func ScopeOf(a Actor) Scope { return Scope{Kind: a.Scope, User: a.UserID} }

// Authorizer checks the permission of each kind of result (§3).
type Authorizer interface {
	// Conversations needs conversations.read; it covers messages too.
	Conversations(ctx context.Context) (Actor, error)
	// Contacts needs contacts.read.
	Contacts(ctx context.Context) (Actor, error)
}

// TxRunner opens the transaction of the company of ctx (*tx.Runner).
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
}

// Inboxes tells, in the transaction of ctx, the inboxes a person may see conversations of.
type Inboxes interface {
	VisibleIDs(ctx context.Context, user uuid.UUID, admin bool) ([]uuid.UUID, error)
}

// RateLimiter spends one event of a policy for a value.
type RateLimiter interface {
	Allow(ctx context.Context, policy, value string) (bool, time.Duration)
}

// PolicySearch is the rate limit policy of searching, per person.
const PolicySearch = "search"

// MessageCursor is where a page of messages ends.
type MessageCursor struct {
	At time.Time
	ID uuid.UUID
}

// ContactCursor is where a page of contacts ends.
type ContactCursor struct {
	Unnamed bool
	Key     string
	ID      uuid.UUID
}

// MessageHit is a message that matched.
type MessageHit struct {
	ID, ConversationID, InboxID, ContactID uuid.UUID
	Seq, Number                            int64
	Kind, SenderType, Status               string
	SenderID                               *uuid.UUID
	SenderLabel, ContactName               string
	Body, AttachmentName                   string
	CreatedAt                              time.Time
}

// ConversationHit is a conversation that matched.
type ConversationHit struct {
	ID, InboxID, ContactID uuid.UUID
	Number                 int64
	Status, ContactName    string
	AssigneeID             *uuid.UUID
	LastActivityAt         time.Time
}

// ContactHit is a contact that matched.
type ContactHit struct {
	ID                 uuid.UUID
	Name, Email, Phone string
	Blocked            bool
	Conversations      int64
	Cursor             ContactCursor
}

// Repository reads, in the transaction of ctx. Query errors that are the time limit come
// back as domain.ErrTimeout.
type Repository interface {
	SetTimeout(ctx context.Context, d time.Duration) error
	Messages(ctx context.Context, tenant uuid.UUID, inboxes []uuid.UUID, scope Scope, q domain.Query, f domain.Filters, after *MessageCursor, limit int) ([]MessageHit, error)
	// WroteIn are the conversations where the person wrote a message or a note (spec 0056).
	WroteIn(ctx context.Context, tenant, user uuid.UUID) ([]uuid.UUID, error)
	ConversationByNumber(ctx context.Context, tenant uuid.UUID, number int64, inboxes []uuid.UUID, scope Scope) (*ConversationHit, error)
	Conversations(ctx context.Context, tenant uuid.UUID, inboxes []uuid.UUID, scope Scope, q domain.Query, f domain.Filters, exclude *uuid.UUID, after *MessageCursor, limit int) ([]ConversationHit, error)
	ContactsExact(ctx context.Context, tenant uuid.UUID, inboxes []uuid.UUID, email, phone string) ([]ContactHit, error)
	Contacts(ctx context.Context, tenant uuid.UUID, inboxes []uuid.UUID, q domain.Query, exclude []uuid.UUID, after *ContactCursor, limit int) ([]ContactHit, error)
}

// Deps are what the use cases need.
type Deps struct {
	Auth    Authorizer
	Tx      TxRunner
	Inboxes Inboxes
	Repo    Repository
	Limiter RateLimiter
	// Timeout bounds each query (§6). 0 means 3 s.
	Timeout time.Duration
	Logger  *slog.Logger
}

// DefaultTimeout is the time limit of a query when Deps.Timeout is 0 (§15 P5).
const DefaultTimeout = 3 * time.Second

// Service implements the use cases.
type Service struct{ d Deps }

// NewService returns the service.
func NewService(d Deps) *Service {
	if d.Timeout <= 0 {
		d.Timeout = DefaultTimeout
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Service{d: d}
}
