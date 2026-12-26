// Package app holds the use cases of notifications (spec 0030): the fan-out of an event to
// notices, the notice center, the preferences, the delayed email, the browser push and the
// daily retention.
package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/notifications/domain"
)

// Actor is the signed-in person in the active company.
type Actor struct {
	TenantID, UserID uuid.UUID
	Admin            bool
}

// Auth returns the signed-in member of the active company (any role).
type Auth interface {
	Member(ctx context.Context) (Actor, error)
}

// TxRunner opens transactions scoped to the company of ctx.
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
}

// TxGlobal opens a transaction without a company (the retention lists the companies).
type TxGlobal interface {
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}

// Access is what a person sees: every inbox, or a list of them.
type Access struct {
	All     bool
	Inboxes []uuid.UUID
}

// Sees reports whether the access covers the inbox.
func (a Access) Sees(inbox uuid.UUID) bool {
	if a.All {
		return true
	}
	for _, id := range a.Inboxes {
		if id == inbox {
			return true
		}
	}
	return false
}

// Cursor is the position after which a page of notices starts.
type Cursor struct {
	At time.Time
	ID uuid.UUID
}

// StoredSubscription is a browser push subscription as stored (Secret is encrypted).
type StoredSubscription struct {
	ID        uuid.UUID
	Secret    []byte
	KeyID     int16
	UserAgent string
	CreatedAt time.Time
}

// Repository is the persistence of notifications, in the transaction of ctx.
type Repository interface {
	// Upsert applies a change to the person's notice of the conversation; changed is false
	// when the event was already counted (spec 0030 §6).
	Upsert(ctx context.Context, id uuid.UUID, c domain.Change) (n domain.Notification, changed bool, err error)
	Get(ctx context.Context, id uuid.UUID) (domain.Notification, error)
	List(ctx context.Context, user uuid.UUID, access Access, unreadOnly bool, after *Cursor, limit int) ([]domain.Notification, error)
	CountUnread(ctx context.Context, user uuid.UUID, access Access, limit int) (int, error)
	MarkRead(ctx context.Context, id, user uuid.UUID, now time.Time) error
	MarkUnread(ctx context.Context, id, user uuid.UUID, now time.Time) error
	ReadAll(ctx context.Context, user uuid.UUID, now time.Time) (int64, error)
	ConversationRead(ctx context.Context, user, conversation uuid.UUID, seq int64, now time.Time) (int64, error)
	// MarkEmailed claims the email of the notice's unread period; ok is false when it is read
	// or another job already claimed it.
	MarkEmailed(ctx context.Context, id uuid.UUID, now time.Time) (n domain.Notification, ok bool, err error)

	// Preferences returns only the stored rows (no defaults).
	Preferences(ctx context.Context, user uuid.UUID) (domain.Preferences, error)
	ReplacePreferences(ctx context.Context, tenant, user uuid.UUID, p domain.Preferences) error
	Settings(ctx context.Context, user uuid.UUID) (domain.Settings, bool, error)
	PutSettings(ctx context.Context, tenant, user uuid.UUID, s domain.Settings) error

	SaveSubscription(ctx context.Context, tenant, user, id uuid.UUID, hash, secret []byte, keyID int16, userAgent string) error
	TrimSubscriptions(ctx context.Context, user uuid.UUID, keep int) error
	DeleteSubscriptionByHash(ctx context.Context, user uuid.UUID, hash []byte) error
	Subscriptions(ctx context.Context, user uuid.UUID) ([]StoredSubscription, error)
	DeleteSubscription(ctx context.Context, id uuid.UUID) error
	TouchSubscription(ctx context.Context, id uuid.UUID, now time.Time) error

	DeleteOld(ctx context.Context, before time.Time) (int64, error)
	Trim(ctx context.Context, keep int) (int64, error)
	// TenantIDs runs in a global transaction.
	TenantIDs(ctx context.Context) ([]uuid.UUID, error)

	// Reminders (spec 0052). InsertReminder returns ok false when the client id of the
	// person was used already.
	InsertReminder(ctx context.Context, r domain.Reminder) (out domain.Reminder, ok bool, err error)
	ReminderByClientID(ctx context.Context, user uuid.UUID, clientID string) (domain.Reminder, error)
	GetReminder(ctx context.Context, id uuid.UUID) (domain.Reminder, error)
	LockReminder(ctx context.Context, id uuid.UUID) (domain.Reminder, error)
	UpdateReminder(ctx context.Context, r domain.Reminder, now time.Time) (domain.Reminder, error)
	DeleteReminder(ctx context.Context, id uuid.UUID) error
	ConversationReminders(ctx context.Context, conversation, user uuid.UUID) ([]domain.Reminder, error)
	PersonReminders(ctx context.Context, user uuid.UUID, status domain.ReminderStatus, after *Cursor, limit int) ([]domain.Reminder, error)
	// CountPendingReminders is how many pending reminders the person has, in all and in the
	// conversation.
	CountPendingReminders(ctx context.Context, user, conversation uuid.UUID) (total, inConversation int, err error)
	// ClaimDueReminders locks the pending reminders whose time came; a second worker skips them.
	ClaimDueReminders(ctx context.Context, now time.Time, limit int) ([]domain.Reminder, error)
	DeleteOldReminders(ctx context.Context, before time.Time) (int64, error)
}

// Brief is what the notice center shows of a conversation.
type Brief struct {
	Number    int64
	ContactID uuid.UUID
	InboxID   uuid.UUID
}

// Recipient is a person an email goes to.
type Recipient struct {
	Email, Name, Locale string
	Verified            bool
}

// Directory reads the other modules, in the transaction of ctx (bootstrap implements it).
type Directory interface {
	// Conversation is the conversation now; domain.ErrNotFound when it is gone.
	Conversation(ctx context.Context, id uuid.UUID) (domain.Conversation, error)
	Briefs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Brief, error)
	// Access is what the person sees in the company; member is false when they left it.
	Access(ctx context.Context, user uuid.UUID) (a Access, member bool, err error)
	InboxMembers(ctx context.Context, inbox uuid.UUID) ([]uuid.UUID, error)
	// InboxLeads are the supervisors and administrators who are members of the inbox (spec 0034).
	InboxLeads(ctx context.Context, inbox uuid.UUID) ([]uuid.UUID, error)
	Recipient(ctx context.Context, user uuid.UUID) (Recipient, error)
	ContactName(ctx context.Context, contact uuid.UUID) (string, error)
	InboxName(ctx context.Context, inbox uuid.UUID) (string, error)
	TenantName(ctx context.Context, tenant uuid.UUID) (string, error)
}

// Enqueuer queues the jobs of the module in the transaction of ctx.
type Enqueuer interface {
	Fanout(ctx context.Context, tenant uuid.UUID, e domain.Event) error
	Email(ctx context.Context, tenant, notification uuid.UUID, unreadSince time.Time, delay time.Duration) error
	Push(ctx context.Context, tenant, notification, event uuid.UUID) error
}

// Publisher tells the person's open panels that their notices changed, in the transaction
// of ctx (delivered on commit).
type Publisher interface {
	NotificationsChanged(ctx context.Context, tenant, user uuid.UUID) error
}

// Email is one notification email. It never carries message text (§5.8).
type Email struct {
	To, Name, TenantName, InboxName, ContactName string
	Reason                                       domain.Reason
	Count                                        int32
	ConversationNumber                           int64
	Link                                         string
}

// Mailer renders and sends a notification email in locale.
type Mailer interface {
	SendNotification(ctx context.Context, locale string, e Email) error
}

// Push is the payload of one browser push (§5.9): never message text.
type Push struct {
	Title, Body, Tag, URL string
}

// Pusher sends one push to a browser; domain.ErrSubscriptionExpired when the browser no
// longer takes it.
type Pusher interface {
	Send(ctx context.Context, s domain.Subscription, p Push) error
	PublicKey() string
}

// Sealer encrypts the push subscriptions at rest (*credcrypt.Keyring).
type Sealer interface {
	Seal(plaintext, aad []byte) (blob []byte, keyID int16, err error)
	Open(blob, aad []byte, keyID int16) ([]byte, error)
}
