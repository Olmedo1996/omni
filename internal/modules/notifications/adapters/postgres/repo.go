// Package postgres implements the notifications persistence port with sqlc. Every method runs
// in the transaction of the context (tx.From), so row level security applies; the list of
// companies of the retention runs without a company.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Olmedo1996/omni/internal/modules/notifications/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/notifications/app"
	"github.com/Olmedo1996/omni/internal/modules/notifications/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds every query so a dead database answers fast.
const QueryTimeout = 2 * time.Second

// Repo is the notifications repository.
type Repo struct{}

var _ app.Repository = Repo{}

func run[T any](ctx context.Context, what string, fn func(ctx context.Context, q *sqlcgen.Queries) (T, error)) (T, error) {
	t, err := tx.From(ctx)
	if err != nil {
		var zero T
		return zero, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	v, err := fn(ctx, sqlcgen.New(t))
	if err == nil {
		return v, nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return v, domain.ErrNotFound
	}
	return v, fmt.Errorf("notifications: %s: %w", what, err)
}

func exec(ctx context.Context, what string, fn func(ctx context.Context, q *sqlcgen.Queries) error) error {
	_, err := run(ctx, what, func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, fn(ctx, q)
	})
	return err
}

func toNotification(r sqlcgen.Notification) domain.Notification {
	return domain.Notification{
		ID: r.ID, TenantID: r.TenantID, UserID: r.UserID, ConversationID: r.ConversationID, InboxID: r.InboxID,
		Reason: domain.Reason(r.Reason), Count: r.Count, ActorType: r.ActorType, ActorID: r.ActorID,
		LastEventID: r.LastEventID, LastSeq: r.LastSeq, ReadAt: r.ReadAt, UnreadSince: r.UnreadSince,
		EmailedAt: r.EmailedAt, LastActivityAt: r.LastActivityAt, CreatedAt: r.CreatedAt,
	}
}

// Upsert implements app.Repository.
func (Repo) Upsert(ctx context.Context, id uuid.UUID, c domain.Change) (domain.Notification, bool, error) {
	var readAt *time.Time
	if c.Read {
		at := c.At
		readAt = &at
	}
	claimed, err := run(ctx, "claim event", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.ClaimNotificationEvent(ctx, sqlcgen.ClaimNotificationEventParams{TenantID: c.TenantID, UserID: c.UserID, EventID: c.EventID})
	})
	if err != nil || claimed == 0 {
		return domain.Notification{}, false, err // 0: the event was already counted
	}
	r, err := run(ctx, "upsert", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.Notification, error) {
		return q.UpsertNotification(ctx, sqlcgen.UpsertNotificationParams{
			ID: id, TenantID: c.TenantID, UserID: c.UserID, ConversationID: c.ConversationID, InboxID: c.InboxID,
			Reason: string(c.Reason), ActorType: c.ActorType, ActorID: c.ActorID, LastEventID: c.EventID,
			LastSeq: c.Seq, ReadAt: readAt, At: c.At,
		})
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Notification{}, false, nil // a message the person already read
	}
	if err != nil {
		return domain.Notification{}, false, err
	}
	return toNotification(r), true, nil
}

// Get implements app.Repository.
func (Repo) Get(ctx context.Context, id uuid.UUID) (domain.Notification, error) {
	r, err := run(ctx, "get", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.Notification, error) {
		return q.GetNotification(ctx, id)
	})
	return toNotification(r), err
}

// List implements app.Repository.
func (Repo) List(ctx context.Context, user uuid.UUID, access app.Access, unreadOnly bool, after *app.Cursor, limit int) ([]domain.Notification, error) {
	p := sqlcgen.ListNotificationsParams{
		UserID: user, AllInboxes: access.All, Inboxes: access.Inboxes, UnreadOnly: unreadOnly, RowLimit: int32(limit), //nolint:gosec // bounded by the service
	}
	if p.Inboxes == nil {
		p.Inboxes = []uuid.UUID{}
	}
	if after != nil {
		p.HasCursor, p.CursorAt, p.CursorID = true, after.At, after.ID
	}
	rows, err := run(ctx, "list", func(ctx context.Context, q *sqlcgen.Queries) ([]sqlcgen.Notification, error) {
		return q.ListNotifications(ctx, p)
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Notification, len(rows))
	for i, r := range rows {
		out[i] = toNotification(r)
	}
	return out, nil
}

// CountUnread implements app.Repository.
func (Repo) CountUnread(ctx context.Context, user uuid.UUID, access app.Access, maxCount int) (int, error) {
	inboxes := access.Inboxes
	if inboxes == nil {
		inboxes = []uuid.UUID{}
	}
	n, err := run(ctx, "count unread", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.CountUnreadNotifications(ctx, sqlcgen.CountUnreadNotificationsParams{
			UserID: user, AllInboxes: access.All, Inboxes: inboxes, RowLimit: int32(maxCount), //nolint:gosec // bounded by the service
		})
	})
	return int(n), err
}

// MarkRead implements app.Repository.
func (Repo) MarkRead(ctx context.Context, id, user uuid.UUID, now time.Time) error {
	_, err := run(ctx, "mark read", func(ctx context.Context, q *sqlcgen.Queries) (uuid.UUID, error) {
		return q.MarkNotificationRead(ctx, sqlcgen.MarkNotificationReadParams{Now: &now, ID: id, UserID: user})
	})
	return err
}

// MarkUnread implements app.Repository.
func (Repo) MarkUnread(ctx context.Context, id, user uuid.UUID, now time.Time) error {
	_, err := run(ctx, "mark unread", func(ctx context.Context, q *sqlcgen.Queries) (uuid.UUID, error) {
		return q.MarkNotificationUnread(ctx, sqlcgen.MarkNotificationUnreadParams{Now: now, ID: id, UserID: user})
	})
	return err
}

// ReadAll implements app.Repository.
func (Repo) ReadAll(ctx context.Context, user uuid.UUID, now time.Time) (int64, error) {
	return run(ctx, "read all", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.MarkAllNotificationsRead(ctx, sqlcgen.MarkAllNotificationsReadParams{Now: &now, UserID: user})
	})
}

// ConversationRead implements app.Repository.
func (Repo) ConversationRead(ctx context.Context, user, conversation uuid.UUID, seq int64, now time.Time) (int64, error) {
	return run(ctx, "conversation read", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.MarkConversationNotificationRead(ctx, sqlcgen.MarkConversationNotificationReadParams{
			Now: &now, UserID: user, ConversationID: conversation, Seq: seq,
		})
	})
}

// MarkEmailed implements app.Repository.
func (Repo) MarkEmailed(ctx context.Context, id uuid.UUID, now time.Time) (domain.Notification, bool, error) {
	r, err := run(ctx, "mark emailed", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.Notification, error) {
		return q.MarkNotificationEmailed(ctx, sqlcgen.MarkNotificationEmailedParams{Now: &now, ID: id})
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Notification{}, false, nil
	}
	if err != nil {
		return domain.Notification{}, false, err
	}
	return toNotification(r), true, nil
}

// Preferences implements app.Repository.
func (Repo) Preferences(ctx context.Context, user uuid.UUID) (domain.Preferences, error) {
	rows, err := run(ctx, "preferences", func(ctx context.Context, q *sqlcgen.Queries) ([]sqlcgen.NotificationPreference, error) {
		return q.ListNotificationPreferences(ctx, user)
	})
	if err != nil {
		return nil, err
	}
	out := domain.Preferences{}
	for _, r := range rows {
		out[domain.Reason(r.Reason)] = domain.Media{InApp: r.InApp, Email: r.Email, Push: r.Push}
	}
	return out, nil
}

// ReplacePreferences implements app.Repository.
func (Repo) ReplacePreferences(ctx context.Context, tenant, user uuid.UUID, p domain.Preferences) error {
	return exec(ctx, "replace preferences", func(ctx context.Context, q *sqlcgen.Queries) error {
		if err := q.DeleteNotificationPreferences(ctx, user); err != nil {
			return err
		}
		for _, r := range domain.Reasons {
			m := p[r]
			if err := q.InsertNotificationPreference(ctx, sqlcgen.InsertNotificationPreferenceParams{
				TenantID: tenant, UserID: user, Reason: string(r), InApp: m.InApp, Email: m.Email, Push: m.Push,
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

// Settings implements app.Repository.
func (Repo) Settings(ctx context.Context, user uuid.UUID) (domain.Settings, bool, error) {
	r, err := run(ctx, "settings", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.NotificationSetting, error) {
		return q.GetNotificationSettings(ctx, user)
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Settings{}, false, nil
	}
	if err != nil {
		return domain.Settings{}, false, err
	}
	return domain.Settings{SoundMode: r.SoundMode, SoundAlways: r.SoundAlways}, true, nil
}

// PutSettings implements app.Repository.
func (Repo) PutSettings(ctx context.Context, tenant, user uuid.UUID, s domain.Settings) error {
	return exec(ctx, "put settings", func(ctx context.Context, q *sqlcgen.Queries) error {
		return q.UpsertNotificationSettings(ctx, sqlcgen.UpsertNotificationSettingsParams{
			TenantID: tenant, UserID: user, SoundMode: s.SoundMode, SoundAlways: s.SoundAlways,
		})
	})
}

// SaveSubscription implements app.Repository.
func (Repo) SaveSubscription(ctx context.Context, tenant, user, id uuid.UUID, hash, secret []byte, keyID int16, userAgent string) error {
	return exec(ctx, "save subscription", func(ctx context.Context, q *sqlcgen.Queries) error {
		return q.UpsertPushSubscription(ctx, sqlcgen.UpsertPushSubscriptionParams{
			ID: id, TenantID: tenant, UserID: user, EndpointHash: hash, Secret: secret, KeyID: keyID, UserAgent: userAgent,
		})
	})
}

// TrimSubscriptions implements app.Repository.
func (Repo) TrimSubscriptions(ctx context.Context, user uuid.UUID, keep int) error {
	return exec(ctx, "trim subscriptions", func(ctx context.Context, q *sqlcgen.Queries) error {
		_, err := q.TrimPushSubscriptions(ctx, sqlcgen.TrimPushSubscriptionsParams{Owner: user, Keep: int64(keep)})
		return err
	})
}

// DeleteSubscriptionByHash implements app.Repository.
func (Repo) DeleteSubscriptionByHash(ctx context.Context, user uuid.UUID, hash []byte) error {
	return exec(ctx, "delete subscription", func(ctx context.Context, q *sqlcgen.Queries) error {
		return q.DeletePushSubscriptionByHash(ctx, sqlcgen.DeletePushSubscriptionByHashParams{UserID: user, EndpointHash: hash})
	})
}

// Subscriptions implements app.Repository.
func (Repo) Subscriptions(ctx context.Context, user uuid.UUID) ([]app.StoredSubscription, error) {
	rows, err := run(ctx, "subscriptions", func(ctx context.Context, q *sqlcgen.Queries) ([]sqlcgen.PushSubscription, error) {
		return q.ListPushSubscriptions(ctx, user)
	})
	if err != nil {
		return nil, err
	}
	out := make([]app.StoredSubscription, len(rows))
	for i, r := range rows {
		out[i] = app.StoredSubscription{ID: r.ID, Secret: r.Secret, KeyID: r.KeyID, UserAgent: r.UserAgent, CreatedAt: r.CreatedAt}
	}
	return out, nil
}

// DeleteSubscription implements app.Repository.
func (Repo) DeleteSubscription(ctx context.Context, id uuid.UUID) error {
	return exec(ctx, "delete subscription", func(ctx context.Context, q *sqlcgen.Queries) error {
		return q.DeletePushSubscription(ctx, id)
	})
}

// TouchSubscription implements app.Repository.
func (Repo) TouchSubscription(ctx context.Context, id uuid.UUID, now time.Time) error {
	return exec(ctx, "touch subscription", func(ctx context.Context, q *sqlcgen.Queries) error {
		return q.TouchPushSubscription(ctx, sqlcgen.TouchPushSubscriptionParams{Now: &now, ID: id})
	})
}

// DeleteOld implements app.Repository.
func (Repo) DeleteOld(ctx context.Context, before time.Time) (int64, error) {
	return run(ctx, "delete old", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		n, err := q.DeleteOldNotifications(ctx, before)
		if err != nil {
			return 0, err
		}
		_, err = q.DeleteOldNotificationEvents(ctx, before)
		return n, err
	})
}

// Trim implements app.Repository.
func (Repo) Trim(ctx context.Context, keep int) (int64, error) {
	return run(ctx, "trim", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.TrimNotifications(ctx, int64(keep))
	})
}

// TenantIDs implements app.Repository (global transaction).
func (Repo) TenantIDs(ctx context.Context) ([]uuid.UUID, error) {
	return run(ctx, "list companies", func(ctx context.Context, q *sqlcgen.Queries) ([]uuid.UUID, error) {
		return q.ListTenantIDsForNotificationSweep(ctx)
	})
}
