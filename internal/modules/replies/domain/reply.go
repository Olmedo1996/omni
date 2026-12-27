package domain

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Limits of spec 0024 §5.1 and §5.2.
const (
	MaxShortcutLen          = 32
	MaxTitleLen             = 80
	MaxBodyLen              = 4096
	MaxSharedReplies        = 1000
	MaxPersonalReplies      = 200
	MaxNameLen              = 80
	MaxActions              = 10
	MaxSharedMacros         = 200
	MaxPersonalMacros       = 50
	MaxIdempotencyKeyLen    = 100
	ApplicationsKeptForDays = 30
)

// Scope says who sees a canned reply or a macro.
type Scope string

// The scopes. A personal one is seen only by its owner, nobody else, not even an admin.
const (
	ScopeShared   Scope = "shared"
	ScopePersonal Scope = "personal"
)

// Valid reports whether s is a scope.
func (s Scope) Valid() bool { return s == ScopeShared || s == ScopePersonal }

// Reply is a canned reply.
type Reply struct {
	ID, TenantID uuid.UUID
	OwnerID      *uuid.UUID // nil = shared
	Shortcut     string
	Title        string
	Body         string
	// Options make the reply a message with options (spec 0062), nil for plain text.
	Options   *Options
	Version   int32
	UpdatedBy *uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Scope of the reply.
func (r Reply) Scope() Scope {
	if r.OwnerID == nil {
		return ScopeShared
	}
	return ScopePersonal
}

// ReplyFields are the editable columns of a canned reply.
type ReplyFields struct {
	Shortcut, Title, Body string
	Options               *Options
}

// Options are the choices of a reply that is a message with options (spec 0062); the
// conversations module checks them again when the message goes.
type Options struct {
	Items      []Option `json:"items"`
	ListButton string   `json:"list_button,omitempty"`
}

// Option is one choice of a message with options.
type Option struct {
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
}

// Limits of options (spec 0062 §5).
const (
	MaxOptions           = 10
	MaxOptionTitle       = 20
	MaxOptionDescription = 72
	MaxListButton        = 20
	MaxOptionsBody       = 1024
)

// newOptions trims the options and checks their limits; titles are unique regardless of
// case.
func newOptions(o *Options) (*Options, []FieldError) {
	if o == nil {
		return nil, nil
	}
	if len(o.Items) == 0 || len(o.Items) > MaxOptions {
		return nil, []FieldError{{"options.items", "count"}}
	}
	out := &Options{ListButton: strings.TrimSpace(o.ListButton), Items: make([]Option, len(o.Items))}
	var bad []FieldError
	if utf8.RuneCountInString(out.ListButton) > MaxListButton || strings.IndexFunc(out.ListButton, unicode.IsControl) >= 0 {
		bad = append(bad, FieldError{"options.list_button", "too_long"})
	}
	seen := map[string]bool{}
	for i, it := range o.Items {
		field := "options.items[" + strconv.Itoa(i) + "]"
		t, d := strings.TrimSpace(it.Title), strings.TrimSpace(it.Description)
		if c := checkLine(t, MaxOptionTitle); c != "" {
			bad = append(bad, FieldError{field + ".title", c})
		} else if k := strings.ToLower(t); seen[k] {
			bad = append(bad, FieldError{field + ".title", "duplicate"})
		} else {
			seen[k] = true
		}
		if d != "" {
			if c := checkLine(d, MaxOptionDescription); c != "" {
				bad = append(bad, FieldError{field + ".description", c})
			}
		}
		out.Items[i] = Option{Title: t, Description: d}
	}
	return out, bad
}

var shortcutRE = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

// NewReplyFields validates and trims the fields of a canned reply. The shortcut is
// lowercased; an unknown variable in the text is ErrUnknownVariable.
func NewReplyFields(shortcut, title, body string, options *Options) (ReplyFields, error) {
	f := ReplyFields{
		Shortcut: strings.ToLower(strings.TrimSpace(shortcut)),
		Title:    strings.TrimSpace(title),
		Body:     strings.TrimRight(body, " \t\r\n"),
	}
	var bad []FieldError
	if !shortcutRE.MatchString(f.Shortcut) {
		bad = append(bad, FieldError{"shortcut", "invalid"})
	}
	if c := checkLine(f.Title, MaxTitleLen); c != "" {
		bad = append(bad, FieldError{"title", c})
	}
	if c := checkText(f.Body); c != "" {
		bad = append(bad, FieldError{"body", c})
	}
	o, obad := newOptions(options)
	bad = append(bad, obad...)
	if o != nil && utf8.RuneCountInString(f.Body) > MaxOptionsBody {
		bad = append(bad, FieldError{"body", "too_long"})
	}
	f.Options = o
	if len(bad) > 0 {
		return ReplyFields{}, &ValidationError{Fields: bad}
	}
	if CheckVariables(f.Body) != "" {
		return ReplyFields{}, ErrUnknownVariable
	}
	return f, nil
}

// checkLine validates a one line text: required, at most limit runes, no control characters.
func checkLine(s string, limit int) string {
	switch {
	case s == "":
		return "required"
	case utf8.RuneCountInString(s) > limit:
		return "too_long"
	case strings.IndexFunc(s, unicode.IsControl) >= 0:
		return "invalid"
	}
	return ""
}

// checkText validates the text of a reply or of a message of a macro.
func checkText(s string) string {
	switch {
	case strings.TrimSpace(s) == "":
		return "required"
	case utf8.RuneCountInString(s) > MaxBodyLen:
		return "too_long"
	case strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r' }) >= 0:
		return "invalid"
	}
	return ""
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
	return "replies: invalid fields (" + strings.Join(parts, ", ") + ")"
}

// Errors of the use cases. The HTTP adapter maps each to its code (spec 0024 §7).
var (
	ErrNotFound        = errors.New("replies: not found")
	ErrForbidden       = errors.New("replies: not allowed")
	ErrShortcutTaken   = errors.New("replies: the shortcut is already used")
	ErrNameTaken       = errors.New("replies: the name is already used")
	ErrVersionConflict = errors.New("replies: version conflict")
	ErrUnknownVariable = errors.New("replies: unknown variable")
	ErrInvalidAction   = errors.New("replies: invalid macro action")
	ErrLimitReached    = errors.New("replies: limit reached")
	ErrMacroChanged    = errors.New("replies: the macro changed")
	// ErrKeyReused: the idempotency key was used for another macro, conversation or person.
	ErrKeyReused = errors.New("replies: idempotency key used for something else")
)
