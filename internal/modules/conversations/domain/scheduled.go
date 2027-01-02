package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Spec 0083: a reply written now that omni sends later, as the person who wrote it.

// ScheduledStatus is where a scheduled message stands.
type ScheduledStatus string

// The states of a scheduled message.
const (
	ScheduledPending   ScheduledStatus = "pending"
	ScheduledSent      ScheduledStatus = "sent"
	ScheduledSkipped   ScheduledStatus = "skipped" // no longer needed: the contact wrote, or it was resolved
	ScheduledFailed    ScheduledStatus = "failed"  // the channel or the person could no longer send it
	ScheduledCancelled ScheduledStatus = "cancelled"
)

// Why a scheduled message did not go.
const (
	ReasonContactReplied = "contact_replied"
	ReasonResolved       = "conversation_resolved"
)

// Bounds of a scheduled message.
const (
	// MinScheduleAhead: sooner than this is sending now.
	MinScheduleAhead = time.Minute
	// MaxScheduleAhead: further than this, the conversation is another one.
	MaxScheduleAhead = 180 * 24 * time.Hour
	// MaxPendingScheduled per conversation.
	MaxPendingScheduled = 10
	// ScheduledBatch bounds the messages sent per company and run.
	ScheduledBatch = 100
	// ScheduledKeep is how long one that did not go stays in the list until dismissed.
	ScheduledKeep = 7 * 24 * time.Hour
)

var (
	// ErrInvalidSchedule says the time is too soon, too far or the text is not valid.
	ErrInvalidSchedule = errors.New("conversations: invalid scheduled message")
	// ErrTooManyScheduled says the conversation already has MaxPendingScheduled waiting.
	ErrTooManyScheduled = errors.New("conversations: too many scheduled messages")
	// ErrScheduleDone says the scheduled message already went, was skipped or cancelled.
	ErrScheduleDone = errors.New("conversations: the scheduled message is no longer pending")
)

// Scheduled is one scheduled message.
type Scheduled struct {
	ID, ConversationID, AuthorID uuid.UUID
	Body                         string
	Format                       BodyFormat
	SendAt                       time.Time
	CancelOnReply                bool
	Status                       ScheduledStatus
	Reason                       string
	MessageID                    *uuid.UUID
	ClientID                     string
	Version                      int32
	CreatedAt, UpdatedAt         time.Time
}

// ScheduleInput is what a person writes to schedule a message, or to change one.
type ScheduleInput struct {
	Body          string
	Format        BodyFormat
	SendAt        time.Time
	CancelOnReply bool
}

// Validate checks the input against now.
func (in ScheduleInput) Validate(now time.Time) error {
	if ValidateBody(in.Body) != nil || !in.Format.OrText().Valid() {
		return ErrInvalidSchedule
	}
	if in.SendAt.Before(now.Add(MinScheduleAhead)) || in.SendAt.After(now.Add(MaxScheduleAhead)) {
		return ErrInvalidSchedule
	}
	return nil
}
