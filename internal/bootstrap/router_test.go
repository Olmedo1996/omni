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
	rec := get(t, bootstrap.NewRouter(discard, dbDown, bootstrap.API{Authn: auth.Anonymous{}}), "/healthz")
	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, `{"status":"ok"}`, rec.Body.String())
}

func TestReadyz(t *testing.T) {
	rec := get(t, bootstrap.NewRouter(discard, dbUp, bootstrap.API{Authn: auth.Anonymous{}}), "/readyz")
	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, `{"status":"ok"}`, rec.Body.String())

	rec = get(t, bootstrap.NewRouter(discard, dbDown, bootstrap.API{Authn: auth.Anonymous{}}), "/readyz")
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
	rec := get(t, bootstrap.NewRouter(discard, dbUp, bootstrap.API{Authn: auth.Anonymous{}}), "/api/v1/nope")
	require.Equal(t, http.StatusNotFound, rec.Code)
	require.Equal(t, "not_found", problem(t, rec)["code"])
}

func TestRouter_WrongMethodIsMethodNotAllowedProblem(t *testing.T) {
	rec := httptest.NewRecorder()
	bootstrap.NewRouter(discard, dbUp, bootstrap.API{Authn: auth.Anonymous{}}).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/healthz", nil))
	require.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	require.Equal(t, "method_not_allowed", problem(t, rec)["code"])
}

func TestRouter_SetsRequestID(t *testing.T) {
	rec := get(t, bootstrap.NewRouter(discard, dbUp, bootstrap.API{Authn: auth.Anonymous{}}), "/healthz")
	require.NotEmpty(t, rec.Header().Get("X-Request-Id"))
}

func TestRouter_TracesRequestsAndLogsTraceID(t *testing.T) {
	spans := tracetest.NewSpanRecorder()
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)))
	t.Cleanup(func() { otel.SetTracerProvider(prev) })

	var logs bytes.Buffer
	h := bootstrap.NewRouter(logging.New(&logs, slog.LevelInfo), dbUp, bootstrap.API{Authn: auth.Anonymous{}})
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
	h := bootstrap.NewRouter(discard, dbUp, bootstrap.API{Authn: auth.Anonymous{}, RateLimit: limit}, me)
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
	h := bootstrap.NewRouter(discard, dbUp, bootstrap.API{Authn: auth.Anonymous{}, RateLimit: httpx.RateLimit(brokenLimiter{}, "ip", nil, discard)}, me)
	require.Equal(t, http.StatusOK, get(t, h, "/api/v1/me").Code)
	require.Equal(t, http.StatusOK, get(t, h, "/readyz").Code)
}

// Spec 0003 §7: auth and profile responses are never cached and no API response leaks
// the URL (with a token) in Referer.
func TestRouter_SecurityHeaders(t *testing.T) {
	ok := func(r chi.Router) {
		for _, p := range []string{"/api/v1/me", "/api/v1/me/sessions", "/api/v1/auth/login", "/api/v1/other",
			"/api/v1/tenant", "/api/v1/tenant/members", "/api/v1/tenants", "/api/v1/invitations/preview", "/api/v1/setup", "/api/v1/tenantsx",
			"/api/v1/inboxes", "/api/v1/inboxes/abc", "/api/v1/inboxes/abc/members", "/api/v1/providers", "/api/v1/providersx"} {
			r.Get(p, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
		}
	}
	h := bootstrap.NewRouter(discard, dbUp, bootstrap.API{Authn: auth.Anonymous{}}, ok)
	for _, p := range []string{"/api/v1/me", "/api/v1/me/sessions", "/api/v1/auth/login",
		"/api/v1/tenant", "/api/v1/tenant/members", "/api/v1/tenants", "/api/v1/invitations/preview", "/api/v1/setup",
		"/api/v1/inboxes", "/api/v1/inboxes/abc", "/api/v1/inboxes/abc/members", "/api/v1/providers"} {
		rec := get(t, h, p)
		require.Equal(t, "no-store", rec.Header().Get("Cache-Control"), p)
		require.Equal(t, "no-referrer", rec.Header().Get("Referrer-Policy"), p)
	}
	for _, p := range []string{"/api/v1/other", "/api/v1/tenantsx", "/api/v1/providersx"} {
		require.Empty(t, get(t, h, p).Header().Get("Cache-Control"), p)
	}
	rec := get(t, h, "/api/v1/other")
	require.Equal(t, "no-referrer", rec.Header().Get("Referrer-Policy"))
	require.Equal(t, "no-referrer", get(t, h, "/api/v1/nope").Header().Get("Referrer-Policy"))
}

// Spec 0003 §5: the CSRF check runs after authentication, inside the API group.
func TestRouter_CSRFAfterAuth(t *testing.T) {
	var seen bool
	csrfMW := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, seen = auth.PrincipalFrom(r.Context())
			next.ServeHTTP(w, r)
		})
	}
	me := func(r chi.Router) {
		r.Post("/api/v1/me", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	}
	h := bootstrap.NewRouter(discard, dbUp, bootstrap.API{Authn: always{}, CSRF: csrfMW}, me)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/me", nil))
	require.Equal(t, http.StatusNoContent, rec.Code)
	require.True(t, seen, "the CSRF middleware sees the principal")
}

type always struct{}

func (always) Authenticate(*http.Request) (auth.Principal, bool, error) {
	return auth.Principal{SessionID: [16]byte{1}}, true, nil
}

// Plan 0004 §6: the company middleware runs after CSRF, so a request rejected by CSRF
// never reaches it.
func TestRouter_AfterCSRFRunsAfterCSRF(t *testing.T) {
	var order []string
	mw := func(name string, stop bool) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				order = append(order, name)
				if stop {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				next.ServeHTTP(w, r)
			})
		}
	}
	me := func(r chi.Router) {
		r.Post("/api/v1/me", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	}
	h := bootstrap.NewRouter(discard, dbUp, bootstrap.API{Authn: always{}, CSRF: mw("csrf", false), AfterCSRF: []func(http.Handler) http.Handler{mw("tenant", false)}}, me)
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/v1/me", nil))
	require.Equal(t, []string{"csrf", "tenant"}, order)

	order = nil
	h = bootstrap.NewRouter(discard, dbUp, bootstrap.API{Authn: always{}, CSRF: mw("csrf", true), AfterCSRF: []func(http.Handler) http.Handler{mw("tenant", false)}}, me)
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/v1/me", nil))
	require.Equal(t, []string{"csrf"}, order)
}
