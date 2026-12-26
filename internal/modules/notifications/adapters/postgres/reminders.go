package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/notifications/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/notifications/app"
	"github.com/Olmedo1996/omni/internal/modules/notifications/domain"
)

func toReminder(r sqlcgen.Reminder) domain.Reminder {
	return domain.Reminder{
		ID: r.ID, TenantID: r.TenantID, ConversationID: r.ConversationID, UserID: r.UserID, CreatedBy: r.CreatedBy,
		DueAt: r.DueAt, Note: r.Note, OnlyIfNoReply: r.OnlyIfNoReply, Status: domain.ReminderStatus(r.Status),
		ArmedAt: r.ArmedAt, ArmedSeq: r.ArmedSeq, NotifiedAt: r.NotifiedAt, DoneAt: r.DoneAt, ClientID: r.ClientID,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func toReminders(rows []sqlcgen.Reminder) []domain.Reminder {
	out := make([]domain.Reminder, len(rows))
	for i, r := range rows {
		out[i] = toReminder(r)
	}
	return out
}

func limit32(n int) int32 { return int32(min(max(n, 1), 1000)) } //nolint:gosec // bounded

// InsertReminder implements app.Repository.
func (Repo) InsertReminder(ctx context.Context, r domain.Reminder) (domain.Reminder, bool, error) {
	row, err := run(ctx, "insert reminder", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.Reminder, error) {
		return q.InsertReminder(ctx, sqlcgen.InsertReminderParams{
			ID: r.ID, TenantID: r.TenantID, ConversationID: r.ConversationID, UserID: r.UserID, CreatedBy: r.CreatedBy,
			DueAt: r.DueAt, Note: r.Note, OnlyIfNoReply: r.OnlyIfNoReply, Now: r.CreatedAt, ArmedSeq: r.ArmedSeq,
			ClientID: r.ClientID,
		})
	})
	if errors.Is(err, domain.ErrNotFound) { // ON CONFLICT DO NOTHING returned no row
		return domain.Reminder{}, false, nil
	}
	if err != nil {
		return domain.Reminder{}, false, err
	}
	return toReminder(row), true, nil
}

// ReminderByClientID implements app.Repository.
func (Repo) ReminderByClientID(ctx context.Context, user uuid.UUID, clientID string) (domain.Reminder, error) {
	row, err := run(ctx, "reminder by client id", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.Reminder, error) {
		return q.GetReminderByClientID(ctx, sqlcgen.GetReminderByClientIDParams{UserID: user, ClientID: &clientID})
	})
	return toReminder(row), err
}

// GetReminder implements app.Repository.
func (Repo) GetReminder(ctx context.Context, id uuid.UUID) (domain.Reminder, error) {
	row, err := run(ctx, "get reminder", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.Reminder, error) {
		return q.GetReminder(ctx, id)
	})
	return toReminder(row), err
}

// LockReminder implements app.Repository.
func (Repo) LockReminder(ctx context.Context, id uuid.UUID) (domain.Reminder, error) {
	row, err := run(ctx, "lock reminder", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.Reminder, error) {
		return q.LockReminder(ctx, id)
	})
	return toReminder(row), err
}

// UpdateReminder implements app.Repository.
func (Repo) UpdateReminder(ctx context.Context, r domain.Reminder, now time.Time) (domain.Reminder, error) {
	row, err := run(ctx, "update reminder", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.Reminder, error) {
		return q.UpdateReminder(ctx, sqlcgen.UpdateReminderParams{
			DueAt: r.DueAt, Note: r.Note, Status: string(r.Status), ArmedAt: r.ArmedAt, ArmedSeq: r.ArmedSeq,
			NotifiedAt: r.NotifiedAt, DoneAt: r.DoneAt, Now: now, ID: r.ID,
		})
	})
	return toReminder(row), err
}

// DeleteReminder implements app.Repository.
func (Repo) DeleteReminder(ctx context.Context, id uuid.UUID) error {
	n, err := run(ctx, "delete reminder", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.DeleteReminder(ctx, id)
	})
	if err == nil && n == 0 {
		return domain.ErrNotFound
	}
	return err
}

// ConversationReminders implements app.Repository.
func (Repo) ConversationReminders(ctx context.Context, conversation, user uuid.UUID) ([]domain.Reminder, error) {
	rows, err := run(ctx, "conversation reminders", func(ctx context.Context, q *sqlcgen.Queries) ([]sqlcgen.Reminder, error) {
		return q.ListConversationReminders(ctx, sqlcgen.ListConversationRemindersParams{ConversationID: conversation, UserID: user})
	})
	return toReminders(rows), err
}

// PersonReminders implements app.Repository.
func (Repo) PersonReminders(ctx context.Context, user uuid.UUID, status domain.ReminderStatus, after *app.Cursor, limit int) ([]domain.Reminder, error) {
	var at *time.Time
	var id *uuid.UUID
	if after != nil {
		at, id = &after.At, &after.ID
	}
	rows, err := run(ctx, "person reminders", func(ctx context.Context, q *sqlcgen.Queries) ([]sqlcgen.Reminder, error) {
		if status == domain.ReminderDone {
			return q.ListPersonDoneReminders(ctx, sqlcgen.ListPersonDoneRemindersParams{UserID: user, AfterAt: at, AfterID: id, Max: limit32(limit)})
		}
		return q.ListPersonReminders(ctx, sqlcgen.ListPersonRemindersParams{UserID: user, Status: string(status), AfterAt: at, AfterID: id, Max: limit32(limit)})
	})
	return toReminders(rows), err
}

// CountPendingReminders implements app.Repository.
func (Repo) CountPendingReminders(ctx context.Context, user, conversation uuid.UUID) (int, int, error) {
	row, err := run(ctx, "count reminders", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.CountPendingRemindersRow, error) {
		return q.CountPendingReminders(ctx, sqlcgen.CountPendingRemindersParams{UserID: user, ConversationID: conversation})
	})
	return int(row.Total), int(row.InConversation), err
}

// ClaimDueReminders implements app.Repository.
func (Repo) ClaimDueReminders(ctx context.Context, now time.Time, limit int) ([]domain.Reminder, error) {
	rows, err := run(ctx, "claim due reminders", func(ctx context.Context, q *sqlcgen.Queries) ([]sqlcgen.Reminder, error) {
		return q.ClaimDueReminders(ctx, sqlcgen.ClaimDueRemindersParams{Now: now, Max: limit32(limit)})
	})
	return toReminders(rows), err
}

// DeleteOldReminders implements app.Repository.
func (Repo) DeleteOldReminders(ctx context.Context, before time.Time) (int64, error) {
	return run(ctx, "delete old reminders", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.DeleteOldReminders(ctx, before)
	})
}

