// Package domain holds the rules of teams that need no infrastructure: names, limits and
// errors (spec 0019).
package domain

import (
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Limits of spec 0019 §4 and §5.
const (
	MaxNameLen           = 60
	MaxDescriptionLen    = 200
	MaxTeamsPerTenant    = 100
	MaxMembersPerRequest = 50
)

// Team is a group of people of a company that conversations are handed to. It grants no
// access to inboxes.
type Team struct {
	ID, TenantID uuid.UUID
	Name         string
	Description  string
	MemberCount  int
	// IsMember says whether the person who asked belongs to it (lists only).
	IsMember  bool
	CreatedAt time.Time
	// AutoAssign: automatic assignment gives its conversations to its members (spec 0027).
	AutoAssign bool
}

// Fields are the columns of a new team.
type Fields struct {
	Name        string
	Description string
}

// Patch is a change to a team: a nil field keeps its value.
type Patch struct {
	Name        *string
	Description *string
	AutoAssign  *bool // spec 0027
}

// NewFields validates the fields of a new team.
func NewFields(name string, description *string) (Fields, error) {
	p, err := NewPatch(&name, description)
	if err != nil {
		return Fields{}, err
	}
	f := Fields{Name: *p.Name}
	if p.Description != nil {
		f.Description = *p.Description
	}
	return f, nil
}

// NewPatch validates and trims the given fields.
func NewPatch(name, description *string) (Patch, error) {
	var (
		p   Patch
		bad []FieldError
	)
	if name != nil {
		n := strings.TrimSpace(*name)
		switch {
		case n == "":
			bad = append(bad, FieldError{"name", "required"})
		case utf8.RuneCountInString(n) > MaxNameLen:
			bad = append(bad, FieldError{"name", "too_long"})
		case strings.IndexFunc(n, unicode.IsControl) >= 0:
			bad = append(bad, FieldError{"name", "invalid"})
		default:
			p.Name = &n
		}
	}
	if description != nil {
		d := strings.TrimSpace(*description)
		switch {
		case utf8.RuneCountInString(d) > MaxDescriptionLen:
			bad = append(bad, FieldError{"description", "too_long"})
		case strings.IndexFunc(d, func(r rune) bool { return unicode.IsControl(r) && r != '\n' }) >= 0:
			bad = append(bad, FieldError{"description", "invalid"})
		default:
			p.Description = &d
		}
	}
	if len(bad) > 0 {
		return Patch{}, &ValidationError{Fields: bad}
	}
	return p, nil
}

// Empty reports whether the patch changes nothing.
func (p Patch) Empty() bool { return p.Name == nil && p.Description == nil && p.AutoAssign == nil }

// CheckMemberCount rejects a request that adds too many members at once, or none.
func CheckMemberCount(n int) error {
	switch {
	case n == 0:
		return &ValidationError{Fields: []FieldError{{"user_ids", "required"}}}
	case n > MaxMembersPerRequest:
		return &ValidationError{Fields: []FieldError{{"user_ids", "too_many"}}}
	}
	return nil
}

// FieldError is one invalid field with a short code.
type FieldError struct{ Field, Code string }

// ValidationError lists invalid fields. It never carries the values.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = f.Field + ": " + f.Code
	}
	return "teams: invalid fields (" + strings.Join(parts, ", ") + ")"
}

// Errors of the team use cases. The HTTP adapter maps each to its code (spec 0019 §5).
var (
	ErrNotFound      = errors.New("teams: not found")
	ErrNameTaken     = errors.New("teams: the name is already used")
	ErrLimitReached  = errors.New("teams: the company has too many teams")
	ErrInvalidMember = errors.New("teams: a person is not a member of the company")
)
