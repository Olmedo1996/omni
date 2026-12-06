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
	"net/netip"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/Olmedo1996/omni/internal/bootstrap"
	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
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
	rec := get(t, bootstrap.NewRouter(discard, dbDown, auth.Anonymous{}, nil), "/healthz")
	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, `{"status":"ok"}`, rec.Body.String())
}

func TestReadyz(t *testing.T) {
	rec := get(t, bootstrap.NewRouter(discard, dbUp, auth.Anonymous{}, nil), "/readyz")
	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, `{"status":"ok"}`, rec.Body.String())

	rec = get(t, bootstrap.NewRouter(discard, dbDown, auth.Anonymous{}, nil), "/readyz")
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
	rec := get(t, bootstrap.NewRouter(discard, dbUp, auth.Anonymous{}, nil), "/api/v1/nope")
	require.Equal(t, http.StatusNotFound, rec.Code)
	require.Equal(t, "not_found", problem(t, rec)["code"])
}

func TestRouter_WrongMethodIsMethodNotAllowedProblem(t *testing.T) {
	rec := httptest.NewRecorder()
	bootstrap.NewRouter(discard, dbUp, auth.Anonymous{}, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/healthz", nil))
	require.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	require.Equal(t, "method_not_allowed", problem(t, rec)["code"])
}

func TestRouter_SetsRequestID(t *testing.T) {
	rec := get(t, bootstrap.NewRouter(discard, dbUp, auth.Anonymous{}, nil), "/healthz")
	require.NotEmpty(t, rec.Header().Get("X-Request-Id"))
}

func TestRouter_TracesRequestsAndLogsTraceID(t *testing.T) {
	spans := tracetest.NewSpanRecorder()
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)))
	t.Cleanup(func() { otel.SetTracerProvider(prev) })

	var logs bytes.Buffer
	h := bootstrap.NewRouter(logging.New(&logs, slog.LevelInfo), dbUp, auth.Anonymous{}, nil)
	get(t, h, "/api/v1/nope")

	ended := spans.Ended()
	require.Len(t, ended, 1)
	require.Equal(t, "GET unmatched", ended[0].Name(), "no route matched: a fixed name, never the raw path")
	traceID := ended[0].SpanContext().TraceID().String()
	require.Contains(t, logs.String(), `"trace_id":"`+traceID+`"`, "the access log line carries the trace id")
	require.Contains(t, logs.String(), `"route":"-"`)
}

type rejectAll struct{}

func (rejectAll) Allow(context.Context, netip.Addr) (bool, time.Duration, error) {
	return false, time.Second, nil
}

// Acceptance criterion 8: the probes never get 429; the API does.
func TestRouter_RateLimitOnlyOnTheAPI(t *testing.T) {
	limit := httpx.RateLimit(rejectAll{}, "ip", nil, discard)
	me := func(r chi.Router) {
		r.Get("/api/v1/me", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	}
	h := bootstrap.NewRouter(discard, dbUp, auth.Anonymous{}, limit, me)
	require.Equal(t, http.StatusOK, get(t, h, "/healthz").Code)
	require.Equal(t, http.StatusOK, get(t, h, "/readyz").Code)
	rec := get(t, h, "/api/v1/me")
	require.Equal(t, http.StatusTooManyRequests, rec.Code)
	require.Equal(t, "rate_limited", problem(t, rec)["code"])
	require.Equal(t, "1", rec.Header().Get("Retry-After"))
}

type brokenLimiter struct{}

func (brokenLimiter) Allow(context.Context, netip.Addr) (bool, time.Duration, error) {
	return false, 0, errors.New("valkey down")
}

// Acceptance criterion 9: with Valkey down the API answers and /readyz stays 200.
func TestRouter_RateLimitFailsOpen(t *testing.T) {
	me := func(r chi.Router) {
		r.Get("/api/v1/me", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	}
	h := bootstrap.NewRouter(discard, dbUp, auth.Anonymous{}, httpx.RateLimit(brokenLimiter{}, "ip", nil, discard), me)
	require.Equal(t, http.StatusOK, get(t, h, "/api/v1/me").Code)
	require.Equal(t, http.StatusOK, get(t, h, "/readyz").Code)
}
