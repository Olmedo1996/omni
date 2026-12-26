package customattrs

import (
	"errors"
	"net/http"

	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// HTTPError translates the errors of a change of values (spec 0038 §4) for the handlers of
// contacts and conversations. ok is false for any other error.
func HTTPError(err error) (*httpx.Error, bool) {
	var unknown *UnknownAttributeError
	var invalid *InvalidValueError
	var tooMany *TooManyChangesError
	var limited *RateLimitedError
	var missing *MissingError
	switch {
	case errors.As(err, &missing):
		e := httpx.NewError(http.StatusUnprocessableEntity, "required_attributes_missing",
			"Fill in the attributes required to resolve the conversation.")
		for _, m := range missing.Missing {
			e.Fields = append(e.Fields, httpx.FieldError{Field: m.Key, Code: "required"})
		}
		return e, true
	case errors.As(err, &unknown):
		e := httpx.NewError(http.StatusUnprocessableEntity, "unknown_attribute", "The company has no attribute with that key.")
		e.Fields = []httpx.FieldError{{Field: unknown.Key, Code: "unknown"}}
		return e, true
	case errors.As(err, &invalid):
		e := httpx.NewError(http.StatusUnprocessableEntity, "invalid_attribute_value", "The value does not fit the type of the attribute.")
		e.Fields = []httpx.FieldError{{Field: invalid.Key, Code: "invalid"}}
		return e, true
	case errors.As(err, &tooMany):
		return httpx.Validation(httpx.FieldError{Field: "set", Code: "too_many"}), true
	case errors.As(err, &limited):
		return httpx.RateLimited(limited.RetryAfter), true
	}
	return nil, false
}
