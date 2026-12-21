// Package domain holds the rules of saved views (spec 0038): a named filter of the inbox or of
// the contacts list, personal or shared with the whole company.
package domain

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Limits of spec 0038 §5.7.
const (
	MaxNameLen   = 60
	MaxPersonal  = 50
	MaxShared    = 30
	TypeConv     = "conversation"
	TypeContacts = "contact"
)

// Condition is one condition of a saved filter: a field, an operator and its values.
type Condition struct {
	Field  string   `json:"field"`
	Op     string   `json:"op"`
	Values []string `json:"values,omitempty"`
}

// Filter is what a view stores; the list that applies it checks its fields (spec 0038 §5.8).
type Filter struct {
	Conditions []Condition `json:"conditions"`
}

// View is a saved filter. OwnerID nil is a view shared with the company.
type View struct {
	ID, TenantID uuid.UUID
	OwnerID      *uuid.UUID
	Type         string
	Name         string
	Filter       Filter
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
