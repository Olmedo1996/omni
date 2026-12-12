package httpx

import (
	"net/http"
	"strconv"
	"strings"
)

// CodePreconditionRequired is the code of a 428: the request needed If-Match and had none.
const CodePreconditionRequired = "precondition_required"

// ParseIfMatch reads the version a client saw from the If-Match header, written as the
// ETag the server sent: a strong tag holding a positive integer, like "3" (quotes
// included). It implements optimistic concurrency (ADR-0022): the caller compares the
// version with the stored one and answers 409 version_conflict if they differ.
//
// A missing header is a 428 (the client must say what it is changing); a malformed one
// is a 422. Weak tags (W/"3"), "*" and lists are not supported on purpose: the only
// valid value is the exact ETag of the resource.
func ParseIfMatch(r *http.Request) (int, *Error) {
	return ParseIfMatchValue(r.Header.Get("If-Match"))
}

// ParseIfMatchValue is ParseIfMatch for a value already read, such as the If-Match
// parameter that the generated strict handlers receive (an empty string if absent).
func ParseIfMatchValue(header string) (int, *Error) {
	raw := strings.TrimSpace(header)
	if raw == "" {
		return 0, NewError(http.StatusPreconditionRequired, CodePreconditionRequired, "If-Match header is required")
	}
	bad := NewError(http.StatusUnprocessableEntity, CodeValidationFailed, `If-Match must be the ETag of the resource, like "3"`)
	if len(raw) < 3 || raw[0] != '"' || raw[len(raw)-1] != '"' {
		return 0, bad
	}
	v, err := strconv.Atoi(raw[1 : len(raw)-1])
	if err != nil || v < 1 {
		return 0, bad
	}
	return v, nil
}

// SetETag writes the ETag of a resource with optimistic concurrency: its version in
// quotes.
func SetETag(w http.ResponseWriter, version int) {
	w.Header().Set("ETag", `"`+strconv.Itoa(version)+`"`)
}
