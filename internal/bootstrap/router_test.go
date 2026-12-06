package bootstrap_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/Olmedo1996/omni/internal/bootstrap"
	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/logging"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func dbDown(context.Context) error { return errors.New("connection refused") }
func dbUp(context.Context) error   { return nil }

func TestHealthz_OKEvenWhenDatabaseIsDown(t *testing.T) {
	rec := get(t, bootstrap.NewRouter(discard, dbDown, auth.Anonymous{}), "/healthz")
	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, `{"status":"ok"}`, rec.Body.String())
}

func TestReadyz(t *testing.T) {
	rec := get(t, bootstrap.NewRouter(discard, dbUp, auth.Anonymous{}), "/readyz")
	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, `{"status":"ok"}`, rec.Body.String())

	rec = get(t, bootstrap.NewRouter(discard, dbDown, auth.Anonymous{}), "/readyz")
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	require.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
	p := problem(t, rec)
	require.Equal(t, "service_unavailable", p["code"])
	require.Equal(t, "/readyz", p["instance"])
	require.Equal(t, rec.Header().Get("X-Request-Id"), p["request_id"])
	require.NotContains(t, rec.Body.String(), "connection refused")
}

func problem(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	require.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
	var p map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &p))
	return p
}

func TestRouter_UnknownRouteIsNotFoundProblem(t *testing.T) {
	rec := get(t, bootstrap.NewRouter(discard, dbUp, auth.Anonymous{}), "/api/v1/nope")
	require.Equal(t, http.StatusNotFound, rec.Code)
	require.Equal(t, "not_found", problem(t, rec)["code"])
}

func TestRouter_WrongMethodIsMethodNotAllowedProblem(t *testing.T) {
	rec := httptest.NewRecorder()
	bootstrap.NewRouter(discard, dbUp, auth.Anonymous{}).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/healthz", nil))
	require.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	require.Equal(t, "method_not_allowed", problem(t, rec)["code"])
}

func TestRouter_SetsRequestID(t *testing.T) {
	rec := get(t, bootstrap.NewRouter(discard, dbUp, auth.Anonymous{}), "/healthz")
	require.NotEmpty(t, rec.Header().Get("X-Request-Id"))
}

func TestRouter_TracesRequestsAndLogsTraceID(t *testing.T) {
	spans := tracetest.NewSpanRecorder()
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)))
	t.Cleanup(func() { otel.SetTracerProvider(prev) })

	var logs bytes.Buffer
	h := bootstrap.NewRouter(logging.New(&logs, slog.LevelInfo), dbUp, auth.Anonymous{})
	get(t, h, "/api/v1/nope")

	ended := spans.Ended()
	require.Len(t, ended, 1)
	require.Equal(t, "GET unmatched", ended[0].Name(), "no route matched: a fixed name, never the raw path")
	traceID := ended[0].SpanContext().TraceID().String()
	require.Contains(t, logs.String(), `"trace_id":"`+traceID+`"`, "the access log line carries the trace id")
	require.Contains(t, logs.String(), `"route":"-"`)
}
