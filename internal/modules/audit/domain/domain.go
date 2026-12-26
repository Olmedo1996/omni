// Package domain holds the rules of reading the company audit log (spec 0050): the filters,
// the page cursor and the retention. Writing lives in internal/platform/audit.
package domain

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Pages and exports.
const (
	DefaultLimit = 50
	MaxLimit     = 100
	MaxExport    = 50_000
)

// Retention bounds (AUDIT_RETENTION_DAYS).
const (
	DefaultRetentionDays = 365
	MinRetentionDays     = 30
	MaxRetentionDays     = 3650
)

// Errors.
var (
	ErrForbidden     = errors.New("audit: forbidden")
	ErrInvalidCursor = errors.New("audit: invalid cursor")
)

// ValidationError names the filters that are wrong.
type ValidationError struct{ Fields []FieldError }

// FieldError is one wrong filter.
type FieldError struct{ Field, Code string }

func (e *ValidationError) Error() string { return fmt.Sprintf("audit: invalid filters %v", e.Fields) }

// RateLimitedError is a read over the per-person limit.
type RateLimitedError struct{ RetryAfter time.Duration }

func (e *RateLimitedError) Error() string { return "audit: too many reads" }

// Filter narrows the log. Zero values do not filter.
type Filter struct {
	ActorID    uuid.UUID
	Action     string
	TargetType string
	TargetID   uuid.UUID
	From, To   time.Time
}

// Validate checks the filters against actions, the closed list of actions with the type of
// their target (internal/platform/audit.Actions).
func (f Filter) Validate(actions map[string]string) error {
	var fields []FieldError
	if f.Action != "" {
		if _, ok := actions[f.Action]; !ok {
			fields = append(fields, FieldError{Field: "action", Code: "unknown"})
		}
	}
	if f.TargetType != "" && !knownTarget(actions, f.TargetType) {
		fields = append(fields, FieldError{Field: "target_type", Code: "unknown"})
	}
	if !f.From.IsZero() && !f.To.IsZero() && f.To.Before(f.From) {
		fields = append(fields, FieldError{Field: "to", Code: "before_from"})
	}
	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}

func knownTarget(actions map[string]string, t string) bool {
	for _, v := range actions {
		if v == t {
			return true
		}
	}
	return false
}

// Change is one field before and after; Secret has neither.
type Change struct {
	Old, New any
	Secret   bool
}

// Entry is one row of the log.
type Entry struct {
	ID          uuid.UUID
	At          time.Time
	ActorType   string
	ActorID     uuid.UUID
	ActorLabel  string
	Action      string
	TargetType  string
	TargetID    uuid.UUID
	TargetLabel string
	Changes     map[string]Change
	IP          string
	UserAgent   string
	RequestID   string
}

// Cursor is the place after the last entry of a page: newest first, by (at, id).
type Cursor struct {
	At time.Time
	ID uuid.UUID
}

// Encode is the opaque text of the cursor.
func (c Cursor) Encode() string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(c.At.UnixMicro(), 10) + "." + c.ID.String()))
}

// DecodeCursor reads a cursor made by Encode.
func DecodeCursor(s string) (Cursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return Cursor{}, ErrInvalidCursor
	}
	at, id, ok := strings.Cut(string(raw), ".")
	if !ok {
		return Cursor{}, ErrInvalidCursor
	}
	us, err := strconv.ParseInt(at, 10, 64)
	if err != nil {
		return Cursor{}, ErrInvalidCursor
	}
	u, err := uuid.Parse(id)
	if err != nil {
		return Cursor{}, ErrInvalidCursor
	}
	return Cursor{At: time.UnixMicro(us).UTC(), ID: u}, nil
}

// Limit is the page size asked for, bounded.
func Limit(n int) int {
	switch {
	case n <= 0:
		return DefaultLimit
	case n > MaxLimit:
		return MaxLimit
	}
	return n
}

// Retention is the days kept, bounded.
func Retention(days int) time.Duration {
	switch {
	case days <= 0:
		days = DefaultRetentionDays
	case days < MinRetentionDays:
		days = MinRetentionDays
	case days > MaxRetentionDays:
		days = MaxRetentionDays
	}
	return time.Duration(days) * 24 * time.Hour
}
