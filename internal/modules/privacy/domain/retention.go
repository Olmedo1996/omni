package domain

import (
	"errors"
	"strings"
	"unicode"
)

// Spec 0085: how long a company keeps its resolved conversations and its files.

// Bounds of the retention, in days.
const (
	MinConversationDays = 30
	MaxRetentionDays    = 3650
	MinFileDays         = 7
	MaxKeepTagLen       = 32
)

var (
	// ErrRetentionRange says a number of days is out of its bounds.
	ErrRetentionRange = errors.New("privacy: retention days out of range")
	// ErrKeepTag says the keep tag is not a valid tag.
	ErrKeepTag = errors.New("privacy: invalid keep tag")
)

// Retention is the company's retention. Zero days is off.
type Retention struct {
	ConversationDays int
	FileDays         int
	KeepTag          string
}

// Normalize checks the bounds and writes the tag as tags are stored (lower case, trimmed).
func (r Retention) Normalize() (Retention, error) {
	if r.ConversationDays != 0 && (r.ConversationDays < MinConversationDays || r.ConversationDays > MaxRetentionDays) {
		return Retention{}, ErrRetentionRange
	}
	if r.FileDays != 0 && (r.FileDays < MinFileDays || r.FileDays > MaxRetentionDays) {
		return Retention{}, ErrRetentionRange
	}
	r.KeepTag = strings.ToLower(strings.TrimSpace(r.KeepTag))
	if len([]rune(r.KeepTag)) > MaxKeepTagLen || strings.IndexFunc(r.KeepTag, unicode.IsControl) >= 0 {
		return Retention{}, ErrKeepTag
	}
	return r, nil
}

// On says whether the retention deletes anything.
func (r Retention) On() bool { return r.ConversationDays > 0 || r.FileDays > 0 }
