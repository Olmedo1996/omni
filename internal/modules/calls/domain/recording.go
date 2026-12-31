package domain

import (
	"errors"
	"time"
)

// RecordingState is how the recording of a call stands (spec 0069 part 3): the browser sends
// parts while it is recording; when the call ends omni joins them (finishing) into one audio
// in the conversation (done), or finds none (empty), or cannot (failed).
type RecordingState string

// States of a recording.
const (
	RecordingRecording RecordingState = "recording"
	RecordingFinishing RecordingState = "finishing"
	RecordingDone      RecordingState = "done"
	RecordingEmpty     RecordingState = "empty"
	RecordingFailed    RecordingState = "failed"
)

// Limits of a recording.
const (
	// MaxPartBytes is the most one part may hold.
	MaxPartBytes = 1 << 20
	// MaxParts is the most parts a recording has.
	MaxParts = 10000
	// PartsAfterEnd is how long after the call ended the browser may still send its last parts,
	// and after which the sweep joins what arrived.
	PartsAfterEnd = 2 * time.Minute
)

// RecordingTypes are the audio formats the browsers record in: Chrome's WebM and Firefox's
// Ogg, both with Opus.
var RecordingTypes = map[string]string{"audio/webm": ".weba", "audio/ogg": ".ogg"}

// Errors of recording.
var (
	// ErrNotRecorded is a part for a call that is not recorded, not the person's, or ended too
	// long ago.
	ErrNotRecorded = errors.New("calls: the call is not being recorded")
	// ErrRecordingType is a recording in a format omni does not keep.
	ErrRecordingType = errors.New("calls: the recording format is not supported")
	// ErrRecordingTooLarge is a part over MaxPartBytes, past MaxParts, or a recording over the
	// most a file may weigh.
	ErrRecordingTooLarge = errors.New("calls: the recording is too large")
)

// TakesParts reports whether the recording of c takes a part at now from its agent: the call
// records, and it is in progress, or ended less than PartsAfterEnd ago and was not joined yet.
func (c Call) TakesParts(now time.Time) bool {
	if !c.Record || c.AcceptedBy == nil {
		return false
	}
	switch c.Recording {
	case "", RecordingRecording:
	default:
		return false
	}
	if c.Status == StatusInProgress {
		return true
	}
	return c.Status == StatusCompleted && c.EndedAt != nil && now.Sub(*c.EndedAt) < PartsAfterEnd
}

// RecordingFilename is the name of the audio of a call: «llamada-2026-12-30-1405.weba».
func RecordingFilename(c Call, contentType string, zone *time.Location) string {
	at := c.RingingAt
	if c.AnsweredAt != nil {
		at = *c.AnsweredAt
	}
	if zone == nil {
		zone = time.UTC
	}
	return "llamada-" + at.In(zone).Format("2006-01-02-1504") + RecordingTypes[contentType]
}
