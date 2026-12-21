// Package customattrs holds what the modules that store custom attribute values (contacts and
// conversations) share with the attributes module (spec 0038): a checked change, its errors and
// the ports through which they ask for checks and types. It has no rules of its own.
package customattrs

import (
	"bytes"
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"time"
)

// Models of the values.
const (
	ModelContact      = "contact"
	ModelConversation = "conversation"
)

// Types of the values, as the filter needs them.
const (
	TypeText     = "text"
	TypeNumber   = "number"
	TypeDate     = "date"
	TypeList     = "list"
	TypeCheckbox = "checkbox"
	TypeLink     = "link"
)

// Changes is a checked change of attribute values: what to set and which keys to remove.
type Changes struct {
	Set   map[string]any
	Unset []string
}

// Empty reports whether the change does nothing.
func (c Changes) Empty() bool { return len(c.Set) == 0 && len(c.Unset) == 0 }

// SetJSON is Set as a JSON object, for `custom_attributes || $1`.
func (c Changes) SetJSON() []byte {
	if len(c.Set) == 0 {
		return []byte("{}")
	}
	b, _ := json.Marshal(c.Set) // strings, json.Number and bools always marshal
	return b
}

// ChangedKeys are the keys whose stored value differs after applying c to current.
func (c Changes) ChangedKeys(current map[string]any) []string {
	var out []string
	for k, v := range c.Set {
		old, ok := current[k]
		if !ok || !Same(old, v) {
			out = append(out, k)
		}
	}
	for _, k := range c.Unset {
		if _, ok := current[k]; ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// Same reports whether two stored values are equal once written as JSON.
func Same(a, b any) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

// UnknownAttributeError names a key that has no definition in the company.
type UnknownAttributeError struct{ Key string }

func (e *UnknownAttributeError) Error() string { return "unknown attribute " + e.Key }

// InvalidValueError names a key whose value does not fit its definition.
type InvalidValueError struct{ Key string }

func (e *InvalidValueError) Error() string { return "invalid value for " + e.Key }

// TooManyChangesError says a request changes more keys than allowed.
type TooManyChangesError struct{}

func (e *TooManyChangesError) Error() string { return "too many attribute changes" }

// Checker checks a change of values against the definitions of a model, inside the caller's
// transaction (the definitions are read FOR SHARE, so a deletion waits for the change).
type Checker interface {
	CheckTx(ctx context.Context, model string, set map[string]json.RawMessage, unset []string) (Changes, error)
}

// Types gives the type of each attribute of a model, inside the caller's transaction, for the
// filter; it also gives the option ids of the lists.
type Types interface {
	TypesTx(ctx context.Context, model string) (map[string]Field, error)
}

// Field is an attribute as the filter sees it.
type Field struct {
	Type    string
	Options []string
}

// Merge returns the values of kept after taking from other the keys kept does not have (spec
// 0038 §5.9: merging contacts fills the empty attributes).
func Merge(kept, other map[string]any) map[string]any {
	out := make(map[string]any, len(kept)+len(other))
	for k, v := range other {
		out[k] = v
	}
	for k, v := range kept {
		out[k] = v
	}
	return out
}

// Path is the JSON path of a key, for `custom_attributes @? path` (the GIN index answers it).
func Path(key string) string { return "$." + strconv.Quote(key) }

// Decode reads stored values; numbers stay exact as json.Number. Empty input is no values.
func Decode(raw []byte) (map[string]any, error) {
	out := map[string]any{}
	if len(raw) == 0 {
		return out, nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := d.Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

// Encode writes values for storage; nil is an empty object.
func Encode(v map[string]any) []byte {
	if len(v) == 0 {
		return []byte("{}")
	}
	b, _ := json.Marshal(v) // stored values are strings, json.Number and bools
	return b
}

// RatePolicy limits changes of values per person (spec 0038 §7): 60 per minute.
const RatePolicy = "attributes_write_user"

// Limiter spends one event of a policy for a value (the person).
type Limiter interface {
	Allow(ctx context.Context, policy, value string) (bool, time.Duration)
}

// RateLimitedError says the person changes values too fast.
type RateLimitedError struct{ RetryAfter time.Duration }

func (e *RateLimitedError) Error() string { return "attribute changes rate limited" }

// Request is a change of values as a client sends it: what to set (raw JSON values) and which
// keys to remove.
type Request struct {
	Set   map[string]json.RawMessage
	Unset []string
}

// RequestFrom builds a Request from decoded JSON (the generated HTTP models decode values as
// any): each value is written back as JSON, which keeps numbers of up to 15 digits exact.
func RequestFrom(set map[string]any, unset []string) (Request, error) {
	r := Request{Set: make(map[string]json.RawMessage, len(set)), Unset: unset}
	for k, v := range set {
		b, err := json.Marshal(v)
		if err != nil {
			return Request{}, &InvalidValueError{Key: k}
		}
		r.Set[k] = b
	}
	return r, nil
}
