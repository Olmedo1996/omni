// Package domain holds the rules of saved views (spec 0038): a named filter of the inbox or of
// the contacts list, personal or shared with the whole company.
package domain

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/platform/listfilter"
)

// Limits of spec 0038 §5.7.
const (
	MaxNameLen   = 60
	MaxPersonal  = 50
	MaxShared    = 30
	TypeConv     = "conversation"
	TypeContacts = "contact"
)

// View is a saved filter. OwnerID nil is a view shared with the company.
type View struct {
	ID, TenantID uuid.UUID
	OwnerID      *uuid.UUID
	Type         string
	Name         string
	Filter       listfilter.Filter
	CreatedBy    uuid.UUID
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Shared reports whether the whole company sees the view.
func (v View) Shared() bool { return v.OwnerID == nil }

// Errors of the views.
var (
	ErrNotFound     = errors.New("view not found")
	ErrNameTaken    = errors.New("another view has that name")
	ErrForbidden    = errors.New("only admins change the shared views")
	ErrLimitReached = errors.New("too many views")
)

// FieldError is a field of a request that is not valid.
type FieldError struct{ Field, Code string }

// ValidationError lists the fields that are not valid.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string { return "validation failed" }

// ValidType reports whether t is a list a view can filter.
func ValidType(t string) bool { return t == TypeConv || t == TypeContacts }

// CheckName trims a name and checks its length.
func CheckName(name string) (string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return "", &ValidationError{Fields: []FieldError{{Field: "name", Code: "required"}}}
	case utf8.RuneCountInString(name) > MaxNameLen:
		return "", &ValidationError{Fields: []FieldError{{Field: "name", Code: "too_long"}}}
	}
	return name, nil
}

// CheckFilter checks the shape and the limits of a filter to store. Its fields are checked when
// a list applies it: a view keeps working when an attribute it names is deleted, and says so.
func CheckFilter(f listfilter.Filter) error {
	if len(f.Conditions) > listfilter.MaxConditions {
		return &listfilter.Error{Index: -1, Reason: "too_many_conditions"}
	}
	for i, c := range f.Conditions {
		if c.Field == "" || c.Op == "" {
			return &listfilter.Error{Index: i, Reason: "required"}
		}
		if len(c.Values) > listfilter.MaxValues {
			return &listfilter.Error{Index: i, Reason: "too_many_values"}
		}
		for _, v := range c.Values {
			if len(v) > listfilter.MaxValueLen {
				return &listfilter.Error{Index: i, Reason: "invalid_value"}
			}
		}
	}
	return nil
}
