// Package listfilter parses the filter of a list of conversations or contacts (spec 0038 §5.8)
// and turns it into a parameterized SQL condition. A filter is an object the server validates,
// never SQL: every value the person sends becomes a query parameter. Conditions on different
// fields must all hold (AND); the values of one condition are alternatives (OR).
package listfilter

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/platform/customattrs"
)

// Limits of spec 0038 §5.7.
const (
	MaxConditions = 15
	MaxValues     = 50
	MaxValueLen   = 500
	// MaxRawLen bounds the filter as it arrives in the URL.
	MaxRawLen = 16 << 10
	// MaxDays bounds the days of before_days and within_days.
	MaxDays = 3650
)

// Operators.
const (
	OpIs         = "is"
	OpIsNot      = "is_not"
	OpContains   = "contains"
	OpGT         = "gt"
	OpLT         = "lt"
	OpBetween    = "between"
	OpBeforeDays = "before_days"
	OpWithinDays = "within_days"
	OpSet        = "set"
	OpNotSet     = "not_set"
)

// Condition is one condition of a filter.
type Condition struct {
	Field  string   `json:"field"`
	Op     string   `json:"op"`
	Values []string `json:"values,omitempty"`
}

// Filter is the parsed filter of a list.
type Filter struct {
	Conditions []Condition `json:"conditions"`
}

// Empty reports whether the filter has no condition.
func (f Filter) Empty() bool { return len(f.Conditions) == 0 }

// Error says which condition of a filter is not valid (422 invalid_filter).
type Error struct {
	// Index is the position of the condition, or -1 when the whole filter is not valid.
	Index  int
	Reason string
}

func (e *Error) Error() string {
	if e.Index < 0 {
		return "invalid filter: " + e.Reason
	}
	return fmt.Sprintf("invalid filter: condition %d: %s", e.Index, e.Reason)
}

// Field reports, in an *Error, the parameter name of the condition for the HTTP problem.
func (e *Error) Field() string {
	if e.Index < 0 {
		return "filter"
	}
	return "filter.conditions." + strconv.Itoa(e.Index)
}

func invalid(i int, reason string) error { return &Error{Index: i, Reason: reason} }

// wire is the filter as JSON: values may be strings, numbers or booleans.
type wire struct {
	Conditions []struct {
		Field  string            `json:"field"`
		Op     string            `json:"op"`
		Values []json.RawMessage `json:"values"`
	} `json:"conditions"`
}

// Parse reads a filter from its JSON text. "" is no filter. It checks the shape and the limits;
// Compile checks fields, operators and values.
func Parse(raw string) (Filter, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Filter{}, nil
	}
	if len(raw) > MaxRawLen {
		return Filter{}, invalid(-1, "too_long")
	}
	var w wire
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	d.UseNumber()
	if err := d.Decode(&w); err != nil {
		return Filter{}, invalid(-1, "not_json")
	}
	if len(w.Conditions) > MaxConditions {
		return Filter{}, invalid(-1, "too_many_conditions")
	}
	out := Filter{Conditions: make([]Condition, 0, len(w.Conditions))}
	for i, c := range w.Conditions {
		if len(c.Values) > MaxValues {
			return Filter{}, invalid(i, "too_many_values")
		}
		cond := Condition{Field: strings.TrimSpace(c.Field), Op: strings.TrimSpace(c.Op)}
		for _, v := range c.Values {
			s, err := scalar(v)
			if err != nil || len(s) > MaxValueLen {
				return Filter{}, invalid(i, "invalid_value")
			}
			cond.Values = append(cond.Values, s)
		}
		out.Conditions = append(out.Conditions, cond)
	}
	return out, nil
}

// Normalize parses and writes back a filter, for storing it in a saved view.
func Normalize(f Filter) []byte {
	if f.Conditions == nil {
		f.Conditions = []Condition{}
	}
	b, _ := json.Marshal(f) // strings only
	return b
}

func scalar(v json.RawMessage) (string, error) {
	v = bytes.TrimSpace(v)
	if len(v) == 0 {
		return "", errors.New("empty")
	}
	switch v[0] {
	case '"':
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			return "", err
		}
		return strings.TrimSpace(s), nil
	case 't', 'f':
		var b bool
		if err := json.Unmarshal(v, &b); err != nil {
			return "", err
		}
		return strconv.FormatBool(b), nil
	default:
		var n json.Number
		if err := json.Unmarshal(v, &n); err != nil {
			return "", err
		}
		return n.String(), nil
	}
}

// Kind is what a field holds, which decides its operators and how its values are read.
type Kind int

// The kinds of fields.
const (
	KindRef       Kind = iota // ids of objects (an inbox, a person), maybe "none"
	KindEnum                  // one of a fixed set of words
	KindTimestamp             // a moment (created_at, last_activity_at)
	KindBool                  // true or false
	KindTag                   // a tag of a conversation
	KindIDs                   // a set of ids worked out by the caller (sla)
	KindAttr                  // a custom attribute; its type decides the rest
	// KindIgnored is a custom attribute that no longer exists: a saved view may still name it,
	// and its condition is left out rather than failing the list (spec 0038 §4).
	KindIgnored
)

// Spec describes a field of a list: what it holds and the SQL expression it reads.
type Spec struct {
	Kind Kind
	// Column is the SQL expression of the field (a column, or for KindAttr the jsonb object
	// of the values). For KindTag it is the id of the conversation.
	Column string
	// Words are the values of a KindEnum.
	Words []string
	// Nullable lets a KindRef take "none" (no value).
	Nullable bool
	// Attr is the custom attribute of a KindAttr (key, type and options).
	Attr customattrs.Field
	Key  string
	// Tags is the SQL of a KindTag: a condition on the conversation id given as %s that holds
	// when the conversation has one of the tags of the parameter given as %s.
	Tags string
}

// Fields resolves the field name of a condition to its spec; false when there is no such field.
type Fields func(name string) (Spec, bool)

// Builder collects a SQL condition and its parameters, numbered after the ones the query
// already has.
type Builder struct {
	args  []any
	first int
}

// NewBuilder returns a builder whose first parameter is $first.
func NewBuilder(first int) *Builder { return &Builder{first: first} }

// Arg adds a parameter and returns its placeholder.
func (b *Builder) Arg(v any) string {
	b.args = append(b.args, v)
	return "$" + strconv.Itoa(b.first+len(b.args)-1)
}

// Args are the parameters, in order.
func (b *Builder) Args() []any { return b.args }

// Compile validates f against the fields of a list and returns one SQL condition ("" when the
// filter is empty) whose parameters go into b. now is the moment relative dates count from.
func Compile(f Filter, fields Fields, b *Builder, now time.Time) (string, error) {
	parts := make([]string, 0, len(f.Conditions))
	for i, c := range f.Conditions {
		spec, ok := fields(c.Field)
		if !ok {
			return "", invalid(i, "unknown_field")
		}
		if spec.Kind == KindIgnored {
			continue
		}
		sql, err := compileOne(c, spec, b, now)
		if err != nil {
			var fe *Error
			if errors.As(err, &fe) {
				fe.Index = i
			}
			return "", err
		}
		parts = append(parts, "("+sql+")")
	}
	return strings.Join(parts, " AND "), nil
}

func needValues(c Condition, least, most int) error {
	if len(c.Values) < least || (most > 0 && len(c.Values) > most) {
		return invalid(0, "wrong_value_count")
	}
	return nil
}

func compileOne(c Condition, s Spec, b *Builder, now time.Time) (string, error) {
	switch s.Kind {
	case KindRef:
		return compileRef(c, s, b)
	case KindIDs:
		return compileIDs(c, s, b)
	case KindEnum:
		return compileEnum(c, s, b)
	case KindTag:
		return compileTag(c, s, b)
	case KindBool:
		if c.Op != OpIs {
			return "", invalid(0, "unknown_operator")
		}
		if err := needValues(c, 1, 1); err != nil {
			return "", err
		}
		v, err := strconv.ParseBool(c.Values[0])
		if err != nil {
			return "", invalid(0, "invalid_value")
		}
		if v {
			return s.Column, nil
		}
		return "NOT " + s.Column, nil
	case KindTimestamp:
		return compileTime(c, s.Column, b, now)
	case KindAttr:
		return compileAttr(c, s, b, now)
	}
	return "", invalid(0, "unknown_field")
}

func compileRef(c Condition, s Spec, b *Builder) (string, error) {
	switch c.Op {
	case OpSet, OpNotSet:
		if !s.Nullable {
			return "", invalid(0, "unknown_operator")
		}
		if c.Op == OpSet {
			return s.Column + " IS NOT NULL", nil
		}
		return s.Column + " IS NULL", nil
	case OpIs, OpIsNot:
	default:
		return "", invalid(0, "unknown_operator")
	}
	if err := needValues(c, 1, 0); err != nil {
		return "", err
	}
	var ids []uuid.UUID
	none := false
	for _, v := range c.Values {
		if v == "none" && s.Nullable {
			none = true
			continue
		}
		u, err := uuid.Parse(v)
		if err != nil {
			return "", invalid(0, "invalid_value")
		}
		ids = append(ids, u)
	}
	var alts []string
	if len(ids) > 0 {
		alts = append(alts, s.Column+" = ANY("+b.Arg(ids)+"::uuid[])")
	}
	if none {
		alts = append(alts, s.Column+" IS NULL")
	}
	in := strings.Join(alts, " OR ")
	if c.Op == OpIs {
		return in, nil
	}
	// A row without a value is "not X" unless "none" is among the values.
	return "NOT COALESCE(" + in + ", false)", nil
}

// compileIDs reads a field whose values the caller already turned into ids (KindIDs): Values
// hold them.
func compileIDs(c Condition, s Spec, b *Builder) (string, error) {
	if c.Op != OpIs {
		return "", invalid(0, "unknown_operator")
	}
	ids := make([]uuid.UUID, 0, len(c.Values))
	for _, v := range c.Values {
		u, err := uuid.Parse(v)
		if err != nil {
			return "", invalid(0, "invalid_value")
		}
		ids = append(ids, u)
	}
	return s.Column + " = ANY(" + b.Arg(ids) + "::uuid[])", nil
}

func compileEnum(c Condition, s Spec, b *Builder) (string, error) {
	if c.Op != OpIs && c.Op != OpIsNot {
		return "", invalid(0, "unknown_operator")
	}
	if err := needValues(c, 1, 0); err != nil {
		return "", err
	}
	for _, v := range c.Values {
		if !contains(s.Words, v) {
			return "", invalid(0, "invalid_value")
		}
	}
	in := s.Column + " = ANY(" + b.Arg(c.Values) + "::text[])"
	if c.Op == OpIs {
		return in, nil
	}
	return "NOT COALESCE(" + in + ", false)", nil
}

func compileTag(c Condition, s Spec, b *Builder) (string, error) {
	switch c.Op {
	case OpIs, OpIsNot:
	default:
		return "", invalid(0, "unknown_operator")
	}
	if err := needValues(c, 1, 0); err != nil {
		return "", err
	}
	tags := make([]string, len(c.Values))
	for i, v := range c.Values {
		tags[i] = strings.ToLower(strings.TrimSpace(v))
	}
	in := fmt.Sprintf(s.Tags, s.Column, b.Arg(tags))
	if c.Op == OpIs {
		return in, nil
	}
	return "NOT (" + in + ")", nil
}

const dateLayout = "2006-01-02"

func days(c Condition) (int, error) {
	if err := needValues(c, 1, 1); err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(c.Values[0])
	if err != nil || n < 0 || n > MaxDays {
		return 0, invalid(0, "invalid_value")
	}
	return n, nil
}

func dates(c Condition, count int) ([]time.Time, error) {
	if err := needValues(c, count, count); err != nil {
		return nil, err
	}
	out := make([]time.Time, count)
	for i, v := range c.Values {
		t, err := time.Parse(dateLayout, v)
		if err != nil {
			return nil, invalid(0, "invalid_value")
		}
		out[i] = t
	}
	return out, nil
}

// compileTime reads a timestamp column. Dates are whole UTC days: gt is after that day, lt before
// it, between both days included.
func compileTime(c Condition, col string, b *Builder, now time.Time) (string, error) {
	switch c.Op {
	case OpGT:
		d, err := dates(c, 1)
		if err != nil {
			return "", err
		}
		return col + " >= " + b.Arg(d[0].AddDate(0, 0, 1)), nil
	case OpLT:
		d, err := dates(c, 1)
		if err != nil {
			return "", err
		}
		return col + " < " + b.Arg(d[0]), nil
	case OpBetween:
		d, err := dates(c, 2)
		if err != nil {
			return "", err
		}
		return col + " >= " + b.Arg(d[0]) + " AND " + col + " < " + b.Arg(d[1].AddDate(0, 0, 1)), nil
	case OpBeforeDays:
		n, err := days(c)
		if err != nil {
			return "", err
		}
		return col + " < " + b.Arg(now.AddDate(0, 0, -n)), nil
	case OpWithinDays:
		n, err := days(c)
		if err != nil {
			return "", err
		}
		return col + " >= " + b.Arg(now.AddDate(0, 0, -n)), nil
	}
	return "", invalid(0, "unknown_operator")
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
