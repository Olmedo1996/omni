package domain

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Spec 0054: what the AI reads from a file of a conversation.

// ReadingKind is what is read: the words of an audio, or (PR 2) an image.
type ReadingKind string

// Kinds of reading.
const (
	ReadingTranscript ReadingKind = "transcript"
	ReadingImage      ReadingKind = "image"
)

// ReadingStatus is where a reading stands.
type ReadingStatus string

// States of a reading: pending until a worker takes it, running during the call, then done,
// failed (it may be asked again) or skipped (the file cannot be read; asking again only helps
// once something changed, like the budget or the model).
const (
	ReadingPending ReadingStatus = "pending"
	ReadingRunning ReadingStatus = "running"
	ReadingDone    ReadingStatus = "done"
	ReadingFailed  ReadingStatus = "failed"
	ReadingSkipped ReadingStatus = "skipped"
)

// Why a reading failed or was skipped, besides the reasons of a ProviderError.
const (
	ReadingTooLarge      = "too_large"
	ReadingTooLong       = "too_long"
	ReadingNotSupported  = "not_supported"
	ReadingFileMissing   = "file_unavailable"
	ReadingNotConfigured = "not_configured"
	ReadingDisabled      = "disabled"
	ReadingBudget        = "budget_reached"
	ReadingEmpty         = "no_speech"
)

// Limits of a transcription (spec 0054 §5).
const (
	MaxAudioBytes      = 25 << 20
	MaxAudioSeconds    = 600
	MaxTranscriptChars = 8000
	// ReadingAttempts is how many times a failure of the provider is tried before the reading
	// fails.
	ReadingAttempts = 3
	// ReadingStaleAfter is when a reading left running belongs to a worker that stopped and
	// may be taken again: longer than the job's own timeout.
	ReadingStaleAfter = 10 * time.Minute
)

// Reading is what the AI read from one file, and where it stands.
type Reading struct {
	ID             uuid.UUID
	AttachmentID   uuid.UUID
	ConversationID uuid.UUID
	Kind           ReadingKind
	Status         ReadingStatus
	Reason         string
	Text           string
	Language       string
	Seconds        int
	ModelID        *uuid.UUID
	Attempt        int
	RequestedBy    *uuid.UUID
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// ErrReadingNotSupported says the file is not of a kind the reading takes.
var ErrReadingNotSupported = &ValidationError{Fields: []FieldError{{"kind", "not_supported"}}}

// TrimTranscript keeps a transcription within MaxTranscriptChars, cut at a space when it can.
func TrimTranscript(s string) string {
	s = strings.TrimSpace(strings.ToValidUTF8(s, ""))
	if utf8.RuneCountInString(s) <= MaxTranscriptChars {
		return s
	}
	r := []rune(s)[:MaxTranscriptChars]
	cut := string(r)
	if i := strings.LastIndexAny(cut, " \n"); i > MaxTranscriptChars*9/10 {
		cut = cut[:i]
	}
	return strings.TrimSpace(cut) + "…"
}

// EstimateAudioSeconds guesses how long an audio is from its size when the provider does not
// say: a voice note at about 16 kbit/s, at least one second.
func EstimateAudioSeconds(size int64) int {
	s := int(size / 2000)
	if s < 1 {
		return 1
	}
	return s
}

// ReadingReason is the reason of a reading that could not be done because of err.
func ReadingReason(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrDisabled):
		return ReadingDisabled
	case errors.Is(err, ErrNotConfigured):
		return ReadingNotConfigured
	case errors.Is(err, ErrBudgetReached):
		return ReadingBudget
	}
	if pe := (*ProviderError)(nil); errors.As(err, &pe) {
		return pe.Reason
	}
	return ""
}
