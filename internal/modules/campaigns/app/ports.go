// Package app holds the use cases of campaigns (spec 0059): writing a campaign, scheduling,
// pausing and cancelling it, sending it to its audience at its pace, its report, and the
// opt-out and opt-in words that change a contact's consent.
package app

import (
	"context"
	"crypto/rand"
	"io"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/campaigns/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/listfilter"
)

// Actor is the person who asks.
type Actor struct{ TenantID, UserID uuid.UUID }

// Authorizer checks who may do what (spec 0059 §3).
type Authorizer interface {
	// Manage needs campaigns.manage (administrators).
	Manage(ctx context.Context) (Actor, error)
	// Read needs campaigns.read (administrators and supervisors).
	Read(ctx context.Context) (Actor, error)
}

// TxRunner opens transactions: of the company of ctx, or global to find due campaigns.
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}

// Cursor is where a page of campaigns continues: after this one, newest first.
type Cursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

// NewRecipient is a contact of the audience, frozen at the start.
type NewRecipient struct {
	ID, CampaignID, ContactID uuid.UUID
	Status                    string
	Reason                    string
}

// Taken is a recipient of the next batch.
type Taken struct{ ID, ContactID uuid.UUID }

// Recipient is a recipient as stored.
type Recipient struct {
	ID, CampaignID, ContactID uuid.UUID
	Status                    string
	Reason                    *string
	ConversationID, MessageID *uuid.UUID
	SentAt                    *time.Time
}

// Finish is how a recipient ended.
type Finish struct {
	ID                        uuid.UUID
	Status, Reason            string
	ConversationID, MessageID *uuid.UUID
	SentAt                    *time.Time
}

// RecipientLine is a line of the recipients list.
type RecipientLine struct {
	ID, ContactID  uuid.UUID
	ContactName    string
	Status         string
	Reason         string
	ConversationID *uuid.UUID
	SentAt         *time.Time
	// Delivery is the state of the message: "" before it is sent, else sent, delivered,
	// read or failed.
	Delivery string
	Replied  bool
}

// Due is a campaign whose next step came.
type Due struct{ TenantID, ID uuid.UUID }

// Repository is the persistence of the module, in the transaction of ctx.
type Repository interface {
	Insert(ctx context.Context, c domain.Campaign) (domain.Campaign, error)
	Get(ctx context.Context, id uuid.UUID) (domain.Campaign, error)
	Lock(ctx context.Context, id uuid.UUID) (domain.Campaign, error)
	List(ctx context.Context, after *Cursor, limit int) ([]domain.Campaign, error)
	// UpdateDraft is domain.ErrNotEditable or ErrVersionConflict when no draft of that version.
	UpdateDraft(ctx context.Context, id uuid.UUID, d domain.Draft, version int, now time.Time) (domain.Campaign, error)
	DeleteDraft(ctx context.Context, id uuid.UUID, version int) (bool, error)
	// SetStatus writes the state fields of c at the version read; ErrVersionConflict otherwise.
	SetStatus(ctx context.Context, c domain.Campaign, version int, now time.Time) (domain.Campaign, error)
	Start(ctx context.Context, id uuid.UUID, now time.Time) (domain.Campaign, bool, error)
	SetNextBatch(ctx context.Context, id uuid.UUID, at, now time.Time) error
	Complete(ctx context.Context, id uuid.UUID, now time.Time) (bool, error)
	AutoPause(ctx context.Context, id uuid.UUID, reason string, now time.Time) (bool, error)
	AddFailure(ctx context.Context, id uuid.UUID, now time.Time) (int, error)
	ResetFailures(ctx context.Context, id uuid.UUID) error

	InsertRecipient(ctx context.Context, r NewRecipient, now time.Time) (bool, error)
	TakePending(ctx context.Context, campaign uuid.UUID, limit int, now time.Time) ([]Taken, error)
	LockRecipient(ctx context.Context, id uuid.UUID) (Recipient, error)
	FinishRecipient(ctx context.Context, f Finish, now time.Time) error
	SkipPending(ctx context.Context, campaign uuid.UUID, reason string, now time.Time) (int64, error)
	FailStaleSending(ctx context.Context, campaign uuid.UUID, before, now time.Time) (int64, error)
	CountOpen(ctx context.Context, campaign uuid.UUID) (pending, sending int, err error)
	Report(ctx context.Context, campaign uuid.UUID) (domain.Report, error)
	Recipients(ctx context.Context, campaign, after uuid.UUID, state string, limit int) ([]RecipientLine, error)

	// Keywords are the company's words; the defaults when it saved none.
	Keywords(ctx context.Context) (domain.Keywords, error)
	// SaveKeywords is ErrVersionConflict when another version is stored.
	SaveKeywords(ctx context.Context, k domain.Keywords, version int, now time.Time) (domain.Keywords, error)
	// InboxProvider is domain.ErrNotFound for an inbox of no company of ctx.
	InboxProvider(ctx context.Context, inbox uuid.UUID) (provider string, archived bool, err error)
	// Due lists, in a global transaction, the campaigns whose start or next batch came.
	Due(ctx context.Context, now time.Time, limit int) ([]Due, error)

	// UnsubscribeToken stores token on the recipient unless it has one, and returns the one kept.
	UnsubscribeToken(ctx context.Context, recipient uuid.UUID, token string, now time.Time) (string, error)
	// ByUnsubscribe is domain.ErrNotFound for a token of no recipient of the company of ctx.
	ByUnsubscribe(ctx context.Context, token string) (Unsubscribed, error)
}

// Unsubscribed is the recipient an unsubscribe link belongs to.
type Unsubscribed struct {
	RecipientID, CampaignID, ContactID uuid.UUID
	CampaignName                       string
}

// AudienceContact is a contact as a campaign sends to it.
type AudienceContact struct {
	ID                 uuid.UUID
	Name, Email, Phone *string
	Consent            string
	Blocked            bool
	Attributes         map[string]any
}

// AudienceCounts are how the contacts of a filter stand for a campaign.
type AudienceCounts struct {
	Total, Blocked, NoPhone, NoEmail int
	Granted, Unknown, Revoked        int
	// PhoneGranted and PhoneNotRevoked are those who would receive it by WhatsApp in each
	// consent mode (blocked left out); EmailGranted and EmailNotRevoked, by email.
	PhoneGranted, PhoneNotRevoked int
	EmailGranted, EmailNotRevoked int
}

// Contacts is the contacts module, in the transaction of ctx.
type Contacts interface {
	Audience(ctx context.Context, f listfilter.Filter, after uuid.UUID, limit int) ([]AudienceContact, error)
	CountAudience(ctx context.Context, f listfilter.Filter) (AudienceCounts, error)
	// ContactForCampaign is false for a contact deleted or merged meanwhile.
	ContactForCampaign(ctx context.Context, id uuid.UUID) (AudienceContact, bool, error)
	// SystemConsent changes the consent with no person; false when it already was so.
	SystemConsent(ctx context.Context, id uuid.UUID, status, source string) (bool, error)
}

// Sent is where a campaign's message went.
type Sent struct{ ConversationID, MessageID uuid.UUID }

// Conversations is the conversations module; each call opens its own transactions.
type Conversations interface {
	// SendTemplate sends the template to the contact through its conversation in the inbox;
	// problem names why it cannot go, err is for what a retry may mend.
	SendTemplate(ctx context.Context, inbox, contact uuid.UUID, name, lang string, vars map[string]string, clientID, campaign string) (Sent, string, error)
	// Reply answers an opt-out or opt-in word in the conversation.
	Reply(ctx context.Context, conversation uuid.UUID, text, clientID string) (sent bool, problem string, err error)
	// SendEmail sends a mail of an email campaign (spec 0059 PR 2) through the contact's
	// conversation in the inbox, with its one-click unsubscribe address.
	SendEmail(ctx context.Context, m CampaignEmail) (Sent, string, error)
}

// CampaignEmail is one mail of an email campaign: its subject and Markdown body are filled.
type CampaignEmail struct {
	Inbox, Contact         uuid.UUID
	Subject, Body          string
	ListUnsubscribe        string // the one-click address (RFC 8058)
	UnsubscribePage        string // the page the link at the mail's foot opens
	ClientID, CampaignName string
}

// Enqueuer queues the jobs in the transaction of ctx (InsertTx).
type Enqueuer interface {
	EnqueueAdvance(ctx context.Context, tenant, campaign uuid.UUID) error
	EnqueueSend(ctx context.Context, tenant, campaign, recipient uuid.UUID) error
	EnqueueReply(ctx context.Context, tenant, conversation, message uuid.UUID, consent string) error
}

// Deps are what the service needs.
type Deps struct {
	Auth          Authorizer
	Tx            TxRunner
	Repo          Repository
	Contacts      Contacts
	Conversations Conversations
	Enqueuer      Enqueuer
	Clock         clock.Clock
	IDs           interface{ New() uuid.UUID }
	Logger        *slog.Logger
	// PublicURL is the address people reach omni at, for the unsubscribe links of a mail.
	PublicURL string
	// Random makes the unsubscribe tokens; crypto/rand when nil.
	Random io.Reader
}

// Service runs the use cases.
type Service struct{ d Deps }

// NewService builds the service.
func NewService(d Deps) *Service {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.Random == nil {
		d.Random = rand.Reader
	}
	return &Service{d: d}
}

func (s *Service) now() time.Time { return s.d.Clock.Now() }
