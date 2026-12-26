// Package domain holds the rules of custom attributes (spec 0038): their definitions and how a
// value is checked against its definition. Pure: no database, no HTTP.
package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Limits of spec 0038 §5.
const (
	MaxPerModel     = 50
	MaxNameLen      = 60
	MaxDescription  = 500
	MaxOptions      = 50
	MaxOptionLen    = 60
	MaxTextLen      = 500
	MaxLinkLen      = 2000
	MaxNumberDigits = 15
	MaxKeyLen       = 40
	// MaxResolveInboxes is how many inboxes a required-to-resolve attribute can name (spec 0053).
	MaxResolveInboxes = 50
	dateLayout        = "2006-01-02"
	numberPrecision   = 1e15
	maxDecimalPlaces  = 6
)

// Model is what an attribute belongs to.
type Model string

// The models.
const (
	ModelContact      Model = "contact"
	ModelConversation Model = "conversation"
)

// Valid reports whether m is a model.
func (m Model) Valid() bool { return m == ModelContact || m == ModelConversation }

// Type is the kind of value of an attribute.
type Type string

// The types (spec 0038 §15 P2).
const (
	TypeText     Type = "text"
	TypeNumber   Type = "number"
	TypeDate     Type = "date"
	TypeList     Type = "list"
	TypeCheckbox Type = "checkbox"
	TypeLink     Type = "link"
)

// Valid reports whether t is a type.
func (t Type) Valid() bool {
	switch t {
	case TypeText, TypeNumber, TypeDate, TypeList, TypeCheckbox, TypeLink:
		return true
	}
	return false
}

// Option is one choice of a list. Values store the id, so renaming the label changes nothing.
type Option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Definition is a custom attribute of a company.
type Definition struct {
	ID, TenantID uuid.UUID
	Model        Model
	Key          string
	Name         string
	Type         Type
	Description  string
	Options      []Option
	// RequiredToResolve: a conversation with this attribute empty cannot be resolved, in
	// ResolveInboxes or, when it is empty, in every inbox (spec 0053).
	RequiredToResolve bool
	ResolveInboxes    []uuid.UUID
	Version           int32
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// Option returns the option with that id.
func (d Definition) Option(id string) (Option, bool) {
	for _, o := range d.Options {
		if o.ID == id {
			return o, true
		}
	}
	return Option{}, false
}

// Errors of the definitions.
var (
	ErrNotFound        = errors.New("attribute not found")
	ErrVersionConflict = errors.New("attribute version conflict")
	ErrDuplicateKey    = errors.New("an attribute already has that key")
	ErrReservedKey     = errors.New("the key is a standard field")
	ErrTooMany         = errors.New("too many attributes")
	ErrOptionInUse     = errors.New("a removed option is in use")
	// ErrKeyBeingCleaned: the values of a deleted attribute with the same key are still being
	// removed.
	ErrKeyBeingCleaned = errors.New("the values of a deleted attribute with that key are being removed")
	// ErrJobTenantMismatch: a job's company is not the one of its transaction.
	ErrJobTenantMismatch = errors.New("job tenant mismatch")
)

// OptionInUseError says how many values use the options a change removes.
type OptionInUseError struct{ Count int64 }

func (e *OptionInUseError) Error() string {
	return fmt.Sprintf("%d values use a removed option", e.Count)
}

// Is makes errors.Is(err, ErrOptionInUse) true.
func (e *OptionInUseError) Is(target error) bool { return target == ErrOptionInUse }

// FieldError is a field of a request that is not valid.
type FieldError struct{ Field, Code string }

// ValidationError lists the fields that are not valid.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string { return "validation failed" }

// Codes of the field errors.
const (
	CodeRequired = "required"
	CodeTooLong  = "too_long"
	CodeInvalid  = "invalid"
	CodeTooMany  = "too_many"
	CodeRepeated = "repeated"
)

var keyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

// reserved are the standard fields of each model: an attribute cannot take their key, so a
// filter never confuses one with the other.
var reserved = map[Model]map[string]bool{
	ModelContact: set("id", "name", "email", "phone", "blocked", "deleted", "created_at", "updated_at", "channel",
		"identities", "notes", "version"),
	ModelConversation: set("id", "number", "status", "priority", "assignee", "assignee_id", "inbox", "inbox_id",
		"team", "team_id", "tag", "tags", "sla", "contact", "contact_id", "created_at", "updated_at",
		"last_activity_at", "unread", "snoozed_until", "version"),
}

func set(keys ...string) map[string]bool {
	out := make(map[string]bool, len(keys))
	for _, k := range keys {
		out[k] = true
	}
	return out
}

// IsReserved reports whether key is a standard field of the model.
func IsReserved(m Model, key string) bool { return reserved[m][key] }

// NewDefinition is what an admin sends to create an attribute.
type NewDefinition struct {
	Model       Model
	Key         string
	Name        string
	Type        Type
	Description string
	Options     []string
	// RequiredToResolve and ResolveInboxes: spec 0053, conversations only.
	RequiredToResolve bool
	ResolveInboxes    []uuid.UUID
}

// Patch is what an admin sends to change an attribute: nil leaves a field as it is. Options
// lists every option that stays, with the id of an existing one or no id for a new one.
type Patch struct {
	Name        *string
	Description *string
	Options     *[]Option
	// RequiredToResolve and ResolveInboxes: spec 0053; nil leaves them as they are.
	RequiredToResolve *bool
	ResolveInboxes    *[]uuid.UUID
}

// CheckNew validates and normalizes a new definition. newID makes the ids of the options.
func CheckNew(in NewDefinition, newID func() string) (Definition, error) {
	var fe []FieldError
	add := func(f, c string) { fe = append(fe, FieldError{Field: f, Code: c}) }
	d := Definition{Model: in.Model, Key: strings.TrimSpace(in.Key), Type: in.Type}
	if !in.Model.Valid() {
		add("model", CodeInvalid)
	}
	if !in.Type.Valid() {
		add("type", CodeInvalid)
	}
	switch {
	case d.Key == "":
		add("key", CodeRequired)
	case !keyRe.MatchString(d.Key):
		add("key", CodeInvalid)
	}
	d.Name, d.Description = checkTexts(in.Name, in.Description, add)
	if in.Type == TypeList {
		opts := make([]Option, 0, len(in.Options))
		for _, l := range in.Options {
			opts = append(opts, Option{ID: newID(), Label: l})
		}
		d.Options = checkOptions(opts, add)
	} else if len(in.Options) > 0 {
		add("options", CodeInvalid)
	}
	d.RequiredToResolve, d.ResolveInboxes = checkResolve(d.Model, in.RequiredToResolve, in.ResolveInboxes, add)
	if len(fe) > 0 {
		return Definition{}, &ValidationError{Fields: fe}
	}
	if IsReserved(d.Model, d.Key) {
		return Definition{}, ErrReservedKey
	}
	return d, nil
}

// Apply validates a patch on d and returns the changed definition and the ids of the options it
// removes. newID makes the ids of new options.
func Apply(d Definition, p Patch, newID func() string) (Definition, []string, error) {
	var fe []FieldError
	add := func(f, c string) { fe = append(fe, FieldError{Field: f, Code: c}) }
	name, desc := d.Name, d.Description
	if p.Name != nil {
		name = *p.Name
	}
	if p.Description != nil {
		desc = *p.Description
	}
	d.Name, d.Description = checkTexts(name, desc, add)
	var removed []string
	if p.Options != nil {
		if d.Type != TypeList {
			add("options", CodeInvalid)
		} else {
			keep := map[string]bool{}
			opts := make([]Option, 0, len(*p.Options))
			for _, o := range *p.Options {
				if o.ID == "" {
					o.ID = newID()
				} else if _, ok := d.Option(o.ID); !ok {
					add("options", CodeInvalid)
					continue
				}
				keep[o.ID] = true
				opts = append(opts, o)
			}
			for _, o := range d.Options {
				if !keep[o.ID] {
					removed = append(removed, o.ID)
				}
			}
			d.Options = checkOptions(opts, add)
		}
	}
	if p.RequiredToResolve != nil || p.ResolveInboxes != nil {
		req, inboxes := d.RequiredToResolve, d.ResolveInboxes
		if p.RequiredToResolve != nil {
			req = *p.RequiredToResolve
		}
		if p.ResolveInboxes != nil {
			inboxes = *p.ResolveInboxes
		}
		d.RequiredToResolve, d.ResolveInboxes = checkResolve(d.Model, req, inboxes, add)
	}
	if len(fe) > 0 {
		return Definition{}, nil, &ValidationError{Fields: fe}
	}
	return d, removed, nil
}

// checkResolve validates the required-to-resolve mark (spec 0053): conversations only, at most
// MaxResolveInboxes inboxes, each once. An attribute that is not required names no inbox.
func checkResolve(m Model, required bool, inboxes []uuid.UUID, add func(string, string)) (bool, []uuid.UUID) {
	if !required {
		if len(inboxes) > 0 {
			add("resolve_inbox_ids", CodeInvalid)
		}
		return false, nil
	}
	if m != ModelConversation {
		add("required_to_resolve", CodeInvalid)
		return false, nil
	}
	if len(inboxes) > MaxResolveInboxes {
		add("resolve_inbox_ids", CodeTooMany)
	}
	seen := map[uuid.UUID]bool{}
	out := make([]uuid.UUID, 0, len(inboxes))
	for _, id := range inboxes {
		if id == uuid.Nil || seen[id] {
			add("resolve_inbox_ids", CodeRepeated)
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return true, out
}

func checkTexts(name, desc string, add func(string, string)) (string, string) {
	name, desc = strings.TrimSpace(name), strings.TrimSpace(desc)
	switch {
	case name == "":
		add("name", CodeRequired)
	case utf8.RuneCountInString(name) > MaxNameLen:
		add("name", CodeTooLong)
	}
	if utf8.RuneCountInString(desc) > MaxDescription {
		add("description", CodeTooLong)
	}
	return name, desc
}

func checkOptions(opts []Option, add func(string, string)) []Option {
	if len(opts) == 0 {
		add("options", CodeRequired)
		return nil
	}
	if len(opts) > MaxOptions {
		add("options", CodeTooMany)
	}
	seen := map[string]bool{}
	out := make([]Option, 0, len(opts))
	for _, o := range opts {
		o.Label = strings.TrimSpace(o.Label)
		low := strings.ToLower(o.Label)
		switch {
		case o.Label == "":
			add("options", CodeRequired)
		case utf8.RuneCountInString(o.Label) > MaxOptionLen:
			add("options", CodeTooLong)
		case seen[low]:
			add("options", CodeRepeated)
		}
		seen[low] = true
		out = append(out, o)
	}
	return out
}

// ErrEmpty says a value is empty: the key is removed instead of stored.
var ErrEmpty = errors.New("empty value")

// Value checks raw against d and returns what is stored: a string, a json.Number or a bool.
// null, "" and blanks return ErrEmpty; anything else that does not fit returns an error.
func (d Definition) Value(raw json.RawMessage) (any, error) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return nil, ErrEmpty
	}
	if strings.HasPrefix(s, `"`) {
		var blank string
		if json.Unmarshal(raw, &blank) == nil && strings.TrimSpace(blank) == "" {
			return nil, ErrEmpty
		}
	}
	if d.Type == TypeCheckbox {
		var b bool
		if err := json.Unmarshal(raw, &b); err != nil {
			return nil, errValue
		}
		return b, nil
	}
	if d.Type == TypeNumber {
		if strings.HasPrefix(s, `"`) {
			return nil, errValue // a number, not a text that looks like one
		}
		var n json.Number
		dec := json.NewDecoder(strings.NewReader(s))
		dec.UseNumber()
		if err := dec.Decode(&n); err != nil {
			return nil, errValue
		}
		return checkNumber(n)
	}
	var str string
	if err := json.Unmarshal(raw, &str); err != nil {
		return nil, errValue
	}
	str = strings.TrimSpace(str)
	if str == "" {
		return nil, ErrEmpty
	}
	switch d.Type {
	case TypeText:
		if utf8.RuneCountInString(str) > MaxTextLen || strings.ContainsAny(str, "\r\n") {
			return nil, errValue
		}
	case TypeDate:
		if _, err := time.Parse(dateLayout, str); err != nil {
			return nil, errValue
		}
	case TypeList:
		if _, ok := d.Option(str); !ok {
			return nil, errValue
		}
	case TypeLink:
		if len(str) > MaxLinkLen {
			return nil, errValue
		}
		u, err := url.Parse(str)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
			return nil, errValue
		}
	default:
		return nil, errValue
	}
	return str, nil
}

var errValue = errors.New("invalid value")

func checkNumber(n json.Number) (any, error) {
	f, err := strconv.ParseFloat(string(n), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || math.Abs(f) >= numberPrecision {
		return nil, errValue
	}
	digits := 0
	decimals, afterPoint := 0, false
	for _, r := range string(n) {
		switch {
		case r == '.':
			afterPoint = true
		case r == 'e' || r == 'E':
			return nil, errValue
		case r >= '0' && r <= '9':
			digits++
			if afterPoint {
				decimals++
			}
		}
	}
	if digits > MaxNumberDigits || decimals > maxDecimalPlaces {
		return nil, errValue
	}
	return n, nil
}
