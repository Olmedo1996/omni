package app

import (
	"encoding/json"
	"errors"
	"sort"

	"github.com/Olmedo1996/omni/internal/modules/attributes/domain"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
)

// MaxChangesPerRequest caps the keys one request sets or removes.
const MaxChangesPerRequest = domain.MaxPerModel

// Check validates a request against the definitions of its model, by key. An empty value
// becomes a removal. A key both set and removed is invalid.
func Check(defs map[string]domain.Definition, set map[string]json.RawMessage, unset []string) (customattrs.Changes, error) {
	if len(set)+len(unset) > MaxChangesPerRequest {
		return customattrs.Changes{}, &customattrs.TooManyChangesError{}
	}
	out := customattrs.Changes{Set: map[string]any{}}
	removing := map[string]bool{}
	for _, k := range unset {
		if _, ok := defs[k]; !ok {
			return customattrs.Changes{}, &customattrs.UnknownAttributeError{Key: k}
		}
		removing[k] = true
	}
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		d, ok := defs[k]
		if !ok {
			return customattrs.Changes{}, &customattrs.UnknownAttributeError{Key: k}
		}
		if removing[k] {
			return customattrs.Changes{}, &customattrs.InvalidValueError{Key: k}
		}
		v, err := d.Value(set[k])
		switch {
		case errors.Is(err, domain.ErrEmpty):
			removing[k] = true
		case err != nil:
			return customattrs.Changes{}, &customattrs.InvalidValueError{Key: k}
		default:
			out.Set[k] = v
		}
	}
	for k := range removing {
		out.Unset = append(out.Unset, k)
	}
	sort.Strings(out.Unset)
	return out, nil
}
