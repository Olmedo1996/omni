package listfilter

import (
	"errors"
	"net/http"

	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// HTTPError translates an *Error into 422 invalid_filter with the condition and the reason in
// fields. ok is false for any other error.
func HTTPError(err error) (*httpx.Error, bool) {
	var fe *Error
	if !errors.As(err, &fe) {
		return nil, false
	}
	e := httpx.NewError(http.StatusUnprocessableEntity, "invalid_filter", "A condition of the filter is not valid.")
	e.Fields = []httpx.FieldError{{Field: fe.Field(), Code: fe.Reason}}
	return e, true
}
