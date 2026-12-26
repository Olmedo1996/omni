package domain

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// ReminderStatus is where a reminder stands (spec 0052 §5.3).
type ReminderStatus string

// Statuses of a reminder.
const (
	ReminderPending   ReminderStatus = "pending"
	ReminderDue       ReminderStatus = "due"
	ReminderDone      ReminderStatus = "done"
	ReminderCancelled ReminderStatus = "cancelled"
)

// Valid reports whether s is a known status.
func (s ReminderStatus) Valid() bool {
	return s == ReminderPending || s == ReminderDue || s == ReminderDone || s == ReminderCancelled
}

// Limits of reminders (§5.1, §5.2).
const (
	ReminderMinAhead         = 5 * time.Minute
	ReminderMaxAhead         = 365 * 24 * time.Hour
	ReminderNoteMax          = 500
	ReminderClientIDMax      = 100
	RemindersPerConversation = 20
	RemindersPerPerson       = 500
	ReminderKeptDays         = 90
	ReminderPageSize         = 50
	ReminderDueBatch         = 200
)

// Reminder is the reminder of one person about one conversation.
type Reminder struct {
	ID, TenantID, ConversationID, UserID uuid.UUID
	CreatedBy                            *uuid.UUID
	DueAt                                time.Time
	Note                                 string
	OnlyIfNoReply                        bool
	Status                               ReminderStatus
	// ArmedAt and ArmedSeq: when it was set or last moved, and the position of the last
	// message of the contact then.
	ArmedAt              time.Time
	ArmedSeq             int64
	NotifiedAt, DoneAt   *time.Time
	ClientID             *string
	CreatedAt, UpdatedAt time.Time
}

// Errors of reminders.
var (
	ErrReminderLimit = errors.New("notifications: too many pending reminders")
	// ErrReminderPerson: the person is not a member who sees the conversation.
	ErrReminderPerson = errors.New("notifications: the person cannot see the conversation")
)

// FieldError is one invalid field and why.
type FieldError struct{ Field, Code string }

// ValidationError lists the invalid fields of a request.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string { return "notifications: invalid reminder" }

// CheckDue checks that a reminder may be due at due, set at now (§5.1).
func CheckDue(due, now time.Time) *FieldError {
	switch {
	case due.Before(now.Add(ReminderMinAhead - time.Second)):
		return &FieldError{"due_at", "too_soon"}
	case due.After(now.Add(ReminderMaxAhead)):
		return &FieldError{"due_at", "too_late"}
	}
	return nil
}

// CleanNote trims a note and checks its length.
func CleanNote(note string) (string, *FieldError) {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > ReminderNoteMax {
		return "", &FieldError{"note", "too_long"}
	}
	return note, nil
}

// Moved returns r set again for due: pending and armed now, whatever its status was (§5.3).
func (r Reminder) Moved(due, now time.Time, lastIncoming int64) Reminder {
	r.DueAt, r.Status, r.ArmedAt, r.ArmedSeq = due, ReminderPending, now, lastIncoming
	r.NotifiedAt, r.DoneAt = nil, nil
	return r
}

// RepliedSince reports whether the contact wrote after the reminder was armed.
func (r Reminder) RepliedSince(lastIncoming int64) bool { return lastIncoming > r.ArmedSeq }

// Visible reports whether the person may see and change r: its person or who set it.
func (r Reminder) Visible(user uuid.UUID) bool {
	return r.UserID == user || (r.CreatedBy != nil && *r.CreatedBy == user)
}

// FireID is the event id of the notice of r at its current time: a retry of the same time
// changes nothing, a reminder moved and due again notifies again.
func (r Reminder) FireID() uuid.UUID {
	return uuid.NewSHA1(r.ID, []byte(r.DueAt.UTC().Format(time.RFC3339Nano)))
}
