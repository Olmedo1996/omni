// Package domain holds the rules of SLA policies and of their deadlines (spec 0034). It is
// pure: no database, no HTTP, no clock of its own.
package domain

import (
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Limits of a policy (§5.2).
const (
	MaxNameLen        = 80
	MaxDescriptionLen = 500
	MinTarget         = 60             // seconds: one minute
	MaxTarget         = 30 * 24 * 3600 // seconds: thirty days
)

// Kind is one target of a policy.
type Kind string

// The three targets (§2).
const (
	FirstResponse Kind = "first_response"
	NextResponse  Kind = "next_response"
	Resolution    Kind = "resolution"
)

// Targets are the seconds of each target; 0 means the policy has none.
type Targets struct {
	FirstResponse int32
	NextResponse  int32
	Resolution    int32
}

// Of returns the seconds of a kind.
func (t Targets) Of(k Kind) int32 {
	switch k {
	case FirstResponse:
		return t.FirstResponse
	case NextResponse:
		return t.NextResponse
	case Resolution:
		return t.Resolution
	}
	return 0
}

// Policy is a set of targets of a company.
type Policy struct {
	ID            uuid.UUID
	Name          string
	Description   string
	Targets       Targets
	BusinessHours bool
	Version       int32
	ArchivedAt    *time.Time
	CreatedAt     time.Time
}

// FieldError names an invalid field of a request.
type FieldError struct {
	Field string
	Code  string
}

// ValidationError is a request with invalid fields (422).
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string { return "sla: invalid fields" }

// Errors of the use cases.
var (
	ErrNotFound        = errors.New("sla: not found")
	ErrForbidden       = errors.New("sla: forbidden")
	ErrNameTaken       = errors.New("sla: name taken")
	ErrVersionConflict = errors.New("sla: version conflict")
	ErrArchived        = errors.New("sla: policy archived")
	ErrResolved        = errors.New("sla: conversation resolved")
)

// Normalize trims and validates the fields a person writes (§5.2).
func (p Policy) Normalize() (Policy, error) {
	var errs []FieldError
	p.Name = strings.TrimSpace(p.Name)
	if n := utf8.RuneCountInString(p.Name); n == 0 || n > MaxNameLen || hasControl(p.Name) {
		errs = append(errs, FieldError{"name", "invalid"})
	}
	p.Description = strings.TrimSpace(p.Description)
	if utf8.RuneCountInString(p.Description) > MaxDescriptionLen || hasControl(strings.ReplaceAll(p.Description, "\n", " ")) {
		errs = append(errs, FieldError{"description", "invalid"})
	}
	hasTarget := false
	for _, t := range []struct {
		field string
		v     int32
	}{{"first_response_seconds", p.Targets.FirstResponse}, {"next_response_seconds", p.Targets.NextResponse}, {"resolution_seconds", p.Targets.Resolution}} {
		if t.v == 0 {
			continue
		}
		hasTarget = true
		if t.v < MinTarget || t.v > MaxTarget {
			errs = append(errs, FieldError{t.field, "invalid"})
		}
	}
	if !hasTarget {
		errs = append(errs, FieldError{"targets", "required"})
	}
	if len(errs) > 0 {
		return Policy{}, &ValidationError{Fields: errs}
	}
	return p, nil
}

func hasControl(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}
