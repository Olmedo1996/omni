// Package httpx holds the HTTP plumbing shared by every module: server lifecycle,
// request id, access log, panic recovery and problem+json errors.
package httpx

import (
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"go.opentelemetry.io/otel/trace"
)

// Generic error codes (spec 0002 §7). A code never changes meaning once published: the
// frontend translates by code. Modules add their own with a module prefix
// ("identity.email_taken").
const (
	CodeBadRequest         = "bad_request"
	CodeValidationFailed   = "validation_failed"
	CodeUnauthorized       = "unauthorized"
	CodeForbidden          = "forbidden"
	CodeNotFound           = "not_found"
	CodeMethodNotAllowed   = "method_not_allowed"
	CodeConflict           = "conflict"
	CodeRateLimited        = "rate_limited"
	CodeInternal           = "internal"
	CodeServiceUnavailable = "service_unavailable"
)

// Problem is the RFC 9457 body every API error uses (contracts/openapi/schemas/problem.yaml).
type Problem struct {
	Type      string       `json:"type"`
	Title     string       `json:"title"`
	Status    int          `json:"status"`
	Code      string       `json:"code"`
	Detail    string       `json:"detail,omitempty"`
	Instance  string       `json:"instance"`
	RequestID string       `json:"request_id"`
	TraceID   string       `json:"trace_id,omitempty"`
	Errors    []FieldError `json:"errors,omitempty"`
	// Meta carries ids a client needs to act on the error (for example the inbox that
	// already has an account). Never secrets or data of other companies.
	Meta map[string]string `json:"meta,omitempty"`
}

// FieldError is one invalid field of a validation_failed problem. Field uses dot
// notation ("address.city").
type FieldError struct {
	Field  string `json:"field"`
	Code   string `json:"code"`
	Detail string `json:"detail,omitempty"`
}

// Error is an error that already knows how it looks at the HTTP edge. HTTP adapters
// translate domain errors into *Error; WriteError turns it into a problem.
type Error struct {
	Status int
	Code   string
	// Detail is shown to the caller only when Status < 500.
	Detail string
	Fields []FieldError
	// Meta is sent as the problem's meta object (4xx only).
	Meta map[string]string
	// RetryAfter is sent as the Retry-After header (429).
	RetryAfter time.Duration
	// Err is the internal cause. It is logged for 5xx and never sent to the caller.
	Err error
}

func (e *Error) Error() string {
	msg := strconv.Itoa(e.Status) + " " + e.Code
	if e.Err != nil {
		msg += ": " + e.Err.Error()
	}
	return msg
}

func (e *Error) Unwrap() error { return e.Err }

// NewError returns an error with any status and code, for module-specific codes.
func NewError(status int, code, detail string) *Error {
	return &Error{Status: status, Code: code, Detail: detail}
}

// BadRequest is a malformed request (invalid JSON, wrong parameter type).
func BadRequest(detail string) *Error {
	return NewError(http.StatusBadRequest, CodeBadRequest, detail)
}

// Validation reports fields with invalid values.
func Validation(fields ...FieldError) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: CodeValidationFailed, Fields: fields}
}

// Unauthorized means there is no valid session.
func Unauthorized() *Error { return NewError(http.StatusUnauthorized, CodeUnauthorized, "") }

// Forbidden means the caller has no permission.
func Forbidden() *Error { return NewError(http.StatusForbidden, CodeForbidden, "") }

// NotFound means the resource does not exist or belongs to another tenant: the two are
// never distinguished, so existence does not leak.
func NotFound() *Error { return NewError(http.StatusNotFound, CodeNotFound, "") }

// MethodNotAllowed means the route exists but not for this method.
func MethodNotAllowed() *Error {
	return NewError(http.StatusMethodNotAllowed, CodeMethodNotAllowed, "")
}

// Conflict is a state or version conflict.
func Conflict(detail string) *Error { return NewError(http.StatusConflict, CodeConflict, detail) }

// RateLimited answers 429 with Retry-After rounded up to whole seconds (at least 1).
func RateLimited(retryAfter time.Duration) *Error {
	return &Error{Status: http.StatusTooManyRequests, Code: CodeRateLimited, RetryAfter: retryAfter}
}

// Internal is an unexpected error; err is logged, never sent.
func Internal(err error) *Error {
	return &Error{Status: http.StatusInternalServerError, Code: CodeInternal, Err: err}
}

// ServiceUnavailable means a dependency (the database) is down; err is logged, never sent.
func ServiceUnavailable(err error) *Error {
	return &Error{Status: http.StatusServiceUnavailable, Code: CodeServiceUnavailable, Err: err}
}

// WriteError writes err as application/problem+json. An *Error (also wrapped) keeps its
// status and code; any other error becomes 500 internal. 5xx are logged with their
// internal cause and never expose it or Detail to the caller.
func WriteError(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	var he *Error
	if !errors.As(err, &he) {
		he = Internal(err)
	}
	ctx := r.Context()
	p := Problem{
		Type:      "about:blank",
		Title:     http.StatusText(he.Status),
		Status:    he.Status,
		Code:      he.Code,
		Detail:    he.Detail,
		Instance:  r.URL.Path,
		RequestID: RequestIDFrom(ctx),
		Errors:    he.Fields,
	}
	if he.Status < http.StatusInternalServerError {
		p.Meta = he.Meta
	}
	if sc := trace.SpanContextFromContext(ctx); sc.HasTraceID() {
		p.TraceID = sc.TraceID().String()
	}
	if he.Status >= http.StatusInternalServerError {
		p.Detail = ""
		attrs := []slog.Attr{slog.String("code", he.Code), slog.Int("status", he.Status), slog.String("request_id", p.RequestID)}
		if err != nil {
			attrs = append(attrs, slog.String("err", err.Error()))
		}
		logger.LogAttrs(ctx, slog.LevelError, "request failed", attrs...)
	}
	if he.Status == http.StatusTooManyRequests {
		secs := max(1, int(math.Ceil(he.RetryAfter.Seconds())))
		w.Header().Set("Retry-After", strconv.Itoa(secs))
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(he.Status)
	_ = json.NewEncoder(w).Encode(p)
}

// NotFoundHandler answers unknown routes with a not_found problem.
func NotFoundHandler(logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { WriteError(w, r, logger, NotFound()) }
}

// MethodNotAllowedHandler answers known routes with the wrong method.
func MethodNotAllowedHandler(logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { WriteError(w, r, logger, MethodNotAllowed()) }
}
