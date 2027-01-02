// Package app holds the use cases of the web widget (spec 0028): the public calls of the
// widget, the settings an admin changes and the jobs.
package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/webchat/domain"
)

// Repository is the persistence of the widget. Every method runs in the transaction of
// ctx and its company.
type Repository interface {
	// Widget returns the settings of a widget; DefaultSettings (version 0) when nobody saved any.
	Widget(ctx context.Context, connection uuid.UUID) (domain.Settings, error)
	// SaveWidget stores the settings if s.Version is the stored one (0: never saved);
	// otherwise domain.ErrVersionConflict.
	SaveWidget(ctx context.Context, connection uuid.UUID, s domain.Settings, now time.Time) (domain.Settings, error)
	InsertVisitor(ctx context.Context, v NewVisitor) (domain.Visitor, error)
	// VisitorByToken returns the live visitor of a token hash, locked. domain.ErrNotFound when
	// none, revoked or expired.
	VisitorByToken(ctx context.Context, hash []byte, now time.Time) (domain.Visitor, error)
	TouchVisitor(ctx context.Context, id uuid.UUID, m domain.Meta, expires, now time.Time) (domain.Visitor, error)
	SetVisitorContact(ctx context.Context, id, contact uuid.UUID, verified *string) (domain.Visitor, error)
	RevokeVisitor(ctx context.Context, id uuid.UUID, now time.Time) error
	MarkOnline(ctx context.Context, ids []uuid.UUID, until time.Time) error
	ContactOnline(ctx context.Context, connection, contact uuid.UUID, now time.Time) (bool, error)
	LatestPage(ctx context.Context, connection, contact uuid.UUID) (string, error)
	// VisitorOf returns the latest visitor of the contact on the connection and whether any
	// of its visitors has the widget open; domain.ErrNotFound when the contact has none.
	VisitorOf(ctx context.Context, connection, contact uuid.UUID, now time.Time) (VisitorPresence, error)
	// VerifiedIdentifier is the identifier the site signed for the contact's newest verified
	// visitor on the connection (spec 0064); domain.ErrNotFound when none.
	VerifiedIdentifier(ctx context.Context, connection, contact uuid.UUID) (string, error)
	DeleteStale(ctx context.Context, before time.Time) (int64, error)
	TenantIDs(ctx context.Context) ([]uuid.UUID, error)
	SeenSeq(ctx context.Context, conversation uuid.UUID) (int64, error)
	ClaimEmailAsk(ctx context.Context, conversation uuid.UUID, now time.Time) (bool, error)
	ClaimNotice(ctx context.Context, conversation uuid.UUID, now, notAfter time.Time) (bool, error)
	AdvanceSeen(ctx context.Context, conversation uuid.UUID, seq int64) (int64, error)
	// MoveVisitors gives the visitors of from (all when ids is nil, else those of ids still on
	// from) to to (spec 0037).
	MoveVisitors(ctx context.Context, from, to uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error)
}

// VisitorPresence is what the conversation panel shows of a visitor (spec 0028 §10).
type VisitorPresence struct {
	Online           bool
	PageURL, Browser string
}

// NewVisitor is a visitor to insert.
type NewVisitor struct {
	ID, ConnectionID uuid.UUID
	TokenHash        []byte
	Origin           string
	Meta             domain.Meta
	ExpiresAt, Now   time.Time
}

// Tx runs functions in a transaction of the company of ctx, or of none for the companies
// list of the cleanup.
type Tx interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}

// Widget is the connection behind a public key, found before any transaction of the company.
type Widget struct {
	TenantID, ConnectionID uuid.UUID
}

// Connections finds widgets by their public key. Each call opens its own short transaction,
// so ctx must have none.
type Connections interface {
	// ByKey returns the active widget connection of a public key: domain.ErrBadKey for a
	// malformed, unknown or disconnected key, or a connection of another provider.
	ByKey(ctx context.Context, key string) (Widget, error)
	// Secrets returns the identity secrets of a widget key.
	Secrets(ctx context.Context, key string) (domain.Secrets, error)
}

// Inbox is the inbox of a widget.
type Inbox struct {
	ID       uuid.UUID
	Name     string
	Archived bool
	// FileKinds is what the inbox takes from customers (spec 0029 §5.14).
	FileKinds []string
}

// Inboxes are what the widget needs of inboxes, in the transaction of ctx.
type Inboxes interface {
	ByConnection(ctx context.Context, connection uuid.UUID) (Inbox, error)
	Members(ctx context.Context, inbox uuid.UUID) ([]uuid.UUID, error)
}

// Agent is what a visitor may see of a person who answers: a name, never a state.
type Agent struct {
	ID   uuid.UUID
	Name string
}

// Agents tells who of the people can receive conversations now and their names.
type Agents interface {
	Receiving(ctx context.Context, users []uuid.UUID) ([]uuid.UUID, error)
	Names(ctx context.Context, users []uuid.UUID) (map[uuid.UUID]string, error)
}

// Contact is what the widget knows of the contact of a visitor.
type Contact struct {
	ID                 uuid.UUID
	Name, Email, Phone *string
	Blocked            bool
}

// Contacts are what the widget needs of contacts, in the transaction of ctx.
type Contacts interface {
	// Resolve returns the contact of an identity on the connection, creating it when new.
	Resolve(ctx context.Context, connection uuid.UUID, externalID string) (Contact, error)
	// SetFields fills name, email and phone, skipping a value another contact holds. Invalid
	// values are a *domain.ValidationError.
	// proved marks the email and phone as proved by the site (its signed claims, spec 0065).
	SetFields(ctx context.Context, contact uuid.UUID, name, email, phone string, proved bool) (Contact, error)
	// Link adds an identity to the contact, or returns the contact that already has it.
	Link(ctx context.Context, contact, connection uuid.UUID, externalID string) (Contact, error)
	Get(ctx context.Context, contact uuid.UUID) (Contact, error)
}

// Conversation is what a visitor sees of a conversation.
type Conversation struct {
	ID       uuid.UUID
	Status   string
	Resolved bool
	LastSeq  int64
	Version  int32
}

// Message is what a visitor sees of a message: no notes, no internal data.
type Message struct {
	ID        uuid.UUID
	Seq       int64
	Incoming  bool // written by the contact
	Body      string
	SenderID  *uuid.UUID
	Delivery  string
	CreatedAt time.Time
	// Attachments are the files of the message, in order (spec 0029).
	Attachments []File
	// Reactions are the contact's and the company's (spec 0045), never the team's own.
	Reactions []Reaction
	// Quote is the message this one quotes (spec 0055), nil for none.
	Quote *Quote
	// Edited and Deleted: the text changed since it was sent, or the message was taken back
	// and has no text nor files (spec 0055).
	Edited, Deleted bool
	// Options are the choices of a message with options (spec 0062), nil otherwise;
	// ChosenKey is the one the visitor chose last.
	Options   []Option
	ChosenKey *string
	// Survey is the satisfaction survey the message carries (spec 0079), nil for none;
	// SurveyID names it before it is read.
	SurveyID *uuid.UUID
	Survey   *Survey
}

// Survey is a satisfaction survey as the visitor answers it inside the chat (spec 0079).
type Survey struct {
	ID        uuid.UUID
	Open      bool
	ExpiresAt time.Time
	// Rating is 1 to 5, nil before an answer.
	Rating  *int
	Comment string
}

// Surveys is the satisfaction surveys module (spec 0079), set late with UseSurveys. Both run in
// the transaction of ctx, for a conversation the widget already checked is its visitor's.
type Surveys interface {
	Surveys(ctx context.Context, conversation uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]Survey, error)
	// Answer returns domain.ErrNotFound for a survey of another conversation, domain.ErrSurveyClosed
	// once it closed and a *domain.ValidationError for a bad rating or comment.
	Answer(ctx context.Context, conversation, survey uuid.UUID, rating int, comment string) (Survey, error)
}

// Option is one choice of a message with options as the visitor sees it.
type Option struct {
	Key, Title, Description string
}

// Quote is a quoted message as the visitor sees it: whose it is and the start of its text.
// Available is false when omni does not have it.
type Quote struct {
	MessageID *uuid.UUID
	Available bool
	Visitor   bool
	Excerpt   string
}

// Reaction is an emoji on a message as the visitor sees it: theirs (Visitor) or the company's.
type Reaction struct {
	Emoji   string
	Visitor bool
}

// File is a file of a message as the visitor sees it.
type File struct {
	ID                    uuid.UUID
	Kind                  string
	Filename, ContentType string
	Size                  int64
	// Status is pending, ready or failed; FailureReason says why a file failed.
	Status, FailureReason string
}

// Incoming is a message the visitor writes.
type Incoming struct {
	Inbox, Contact, Connection, Visitor uuid.UUID
	ProviderID, Body                    string
	// Files are the visitor's uploads to send with it, in order.
	Files []uuid.UUID
	// ReplyTo is the message of the conversation the visitor quoted (spec 0055), nil for none.
	ReplyTo *uuid.UUID
	// Option is the option the visitor picked (spec 0062), nil for a typed message.
	Option *OptionPick
}

// OptionPick is an option of a message with options the visitor tapped.
type OptionPick struct {
	MessageID uuid.UUID
	Key       string
}

// Conversations are what the widget needs of conversations, in the transaction of ctx.
// Every call checks that the conversation is of the inbox and the contact.
type Conversations interface {
	// Latest is the newest conversation of the contact in the inbox; domain.ErrNotFound when none.
	Latest(ctx context.Context, inbox, contact uuid.UUID) (Conversation, error)
	// Record stores a message of the contact (idempotent per provider id); created is false
	// on a replay. A file that is not a ready upload of the visitor is
	// domain.ErrAttachmentNotAvailable.
	Record(ctx context.Context, in Incoming) (Message, uuid.UUID, bool, error)
	// Messages returns the newest page of messages with seq < before (0: no bound) and
	// seq > after, oldest first; more is true when older ones remain.
	Messages(ctx context.Context, inbox, contact, conversation uuid.UUID, before, after int64, limit int) ([]Message, bool, error)
	Read(ctx context.Context, inbox, contact, conversation uuid.UUID, seq int64) error
	Resolve(ctx context.Context, inbox, contact, conversation uuid.UUID, version int32) (Conversation, error)
	// Visible says whether the message is one the contact sees in the inbox: a message, not
	// a note, of one of its conversations there. domain.ErrNotFound otherwise.
	Visible(ctx context.Context, inbox, contact, message uuid.UUID) error
	// React stores the visitor's reaction (emoji "" removes it) to a message of the company
	// in their conversation (spec 0045); domain.ErrNotFound for any other message.
	React(ctx context.Context, inbox, contact, conversation, message uuid.UUID, emoji string) error
}

// Files is what the widget needs to know of the attachments module (spec 0029).
type Files interface {
	// Enabled is false when no storage is configured.
	Enabled() bool
	// MaxBytes is the largest file.
	MaxBytes() int64
}

// Typing tells the agents of an inbox that the visitor is writing or stopped.
type Typing interface {
	VisitorTyping(ctx context.Context, inbox, conversation, contact uuid.UUID, on bool) error
}
