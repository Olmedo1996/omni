package httpx_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"

	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// writeErr runs WriteError behind RequestID and returns the response and the log output.
func writeErr(t *testing.T, err error, mutate func(*http.Request) *http.Request) (*httptest.ResponseRecorder, map[string]any, string) {
	t.Helper()
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	h := httpx.RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if mutate != nil {
			r = mutate(r)
		}
		httpx.WriteError(w, r, logger, err)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/things/42?token=secret", nil)
	req.Header.Set(httpx.RequestIDHeader, "req-1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	require.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	return rec, body, logs.String()
}

func TestWriteError_KnownErrors(t *testing.T) {
	tests := []struct {
		err    error
		status int
		code   string
	}{
		{httpx.BadRequest("bad json"), 400, "bad_request"},
		{httpx.Validation(httpx.FieldError{Field: "email", Code: "invalid_format"}), 422, "validation_failed"},
		{httpx.Unauthorized(), 401, "unauthorized"},
		{httpx.Forbidden(), 403, "forbidden"},
		{httpx.NotFound(), 404, "not_found"},
		{httpx.MethodNotAllowed(), 405, "method_not_allowed"},
		{httpx.Conflict("version changed"), 409, "conflict"},
		{httpx.RateLimited(time.Second), 429, "rate_limited"},
		{httpx.Internal(errors.New("boom")), 500, "internal"},
		{httpx.ServiceUnavailable(errors.New("db down")), 503, "service_unavailable"},
		{httpx.NewError(409, "identity.email_taken", "email already in use"), 409, "identity.email_taken"},
	}
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			rec, body, _ := writeErr(t, tt.err, nil)
			require.Equal(t, tt.status, rec.Code)
			require.Equal(t, "about:blank", body["type"])
			require.Equal(t, http.StatusText(tt.status), body["title"])
			require.EqualValues(t, tt.status, body["status"])
			require.Equal(t, tt.code, body["code"])
			require.Equal(t, "/api/v1/things/42", body["instance"], "path without query string")
			require.Equal(t, "req-1", body["request_id"])
			require.NotContains(t, body, "trace_id", "no active trace")
		})
	}
}

func TestWriteError_DetailOnlyBelow500(t *testing.T) {
	_, body, _ := writeErr(t, httpx.Conflict("version changed"), nil)
	require.Equal(t, "version changed", body["detail"])

	e := httpx.NewError(http.StatusServiceUnavailable, "service_unavailable", "pq: password authentication failed for omni")
	_, body, _ = writeErr(t, e, nil)
	require.NotContains(t, body, "detail")
}

func TestWriteError_UnknownErrorIsInternalAndLogged(t *testing.T) {
	rec, body, logs := writeErr(t, fmt.Errorf("repo: %w", errors.New("connection reset by peer")), nil)
	require.Equal(t, http.StatusInternalServerError, rec.Code)
	require.Equal(t, "internal", body["code"])
	require.NotContains(t, body, "detail")
	require.NotContains(t, rec.Body.String(), "connection reset")
	require.Contains(t, logs, "connection reset by peer")
	require.Contains(t, logs, `"code":"internal"`)
	require.NotContains(t, logs, "token=secret")
}

func TestWriteError_WrappedHTTPError(t *testing.T) {
	rec, body, logs := writeErr(t, fmt.Errorf("handler: %w", httpx.NotFound()), nil)
	require.Equal(t, http.StatusNotFound, rec.Code)
	require.Equal(t, "not_found", body["code"])
	require.Empty(t, logs, "4xx are not logged")
}

func TestWriteError_ServiceUnavailableLogsCause(t *testing.T) {
	_, _, logs := writeErr(t, httpx.ServiceUnavailable(errors.New("dial tcp: connection refused")), nil)
	require.Contains(t, logs, "connection refused")
}

func TestWriteError_ValidationFields(t *testing.T) {
	_, body, _ := writeErr(t, httpx.Validation(
		httpx.FieldError{Field: "email", Code: "invalid_format", Detail: "not an email"},
		httpx.FieldError{Field: "address.city", Code: "required"},
	), nil)
	require.Equal(t, []any{
		map[string]any{"field": "email", "code": "invalid_format", "detail": "not an email"},
		map[string]any{"field": "address.city", "code": "required"},
	}, body["errors"])
}

func TestWriteError_TraceID(t *testing.T) {
	sc := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{0x4b, 0xf9, 0x2f, 0x35, 0x77, 0xb3, 0x4d, 0xa6, 0xa3, 0xce, 0x92, 0x9d, 0x0e, 0x0e, 0x47, 0x36},
		SpanID:     trace.SpanID{0x00, 0xf0, 0x67, 0xaa, 0x0b, 0xa9, 0x02, 0xb7},
		TraceFlags: trace.FlagsSampled,
	})
	_, body, _ := writeErr(t, httpx.NotFound(), func(r *http.Request) *http.Request {
		return r.WithContext(trace.ContextWithSpanContext(r.Context(), sc))
	})
	require.Equal(t, "4bf92f3577b34da6a3ce929d0e0e4736", body["trace_id"])
}

func TestWriteError_RetryAfter(t *testing.T) {
	rec, _, _ := writeErr(t, httpx.RateLimited(1200*time.Millisecond), nil)
	require.Equal(t, "2", rec.Header().Get("Retry-After"), "rounded up to whole seconds")

	rec, _, _ = writeErr(t, httpx.RateLimited(0), nil)
	require.Equal(t, "1", rec.Header().Get("Retry-After"), "never 0")
}

func TestRequestErrorHandler(t *testing.T) {
	rec := httptest.NewRecorder()
	httpx.RequestErrorHandler(rec, httptest.NewRequest(http.MethodPost, "/api/v1/me", nil), errors.New("invalid character"))
	require.Equal(t, http.StatusBadRequest, rec.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "bad_request", body["code"])
}

func TestWriteError_MetaOnlyOn4xx(t *testing.T) {
	for status, want := range map[int]bool{http.StatusConflict: true, http.StatusServiceUnavailable: false} {
		rec := httptest.NewRecorder()
		e := httpx.NewError(status, "x", "")
		e.Meta = map[string]string{"inbox_id": "abc"}
		httpx.WriteError(rec, httptest.NewRequest(http.MethodGet, "/", nil), slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), e)
		var p httpx.Problem
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &p))
		if want {
			require.Equal(t, map[string]string{"inbox_id": "abc"}, p.Meta)
		} else {
			require.Nil(t, p.Meta, "5xx never carries meta")
		}
	}
}
