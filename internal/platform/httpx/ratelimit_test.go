package httpx_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

type fakeLimiter struct {
	allowed    bool
	retryAfter time.Duration
	err        error
	seen       []netip.Addr
}

func (f *fakeLimiter) Allow(_ context.Context, ip netip.Addr) (bool, time.Duration, error) {
	f.seen = append(f.seen, ip)
	return f.allowed, f.retryAfter, f.err
}

func metricSum(t *testing.T, reader *sdkmetric.ManualReader, name string) int64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))
	var total int64
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != name {
				continue
			}
			for _, dp := range m.Data.(metricdata.Sum[int64]).DataPoints {
				v, ok := dp.Attributes.Value("policy")
				require.True(t, ok)
				require.Equal(t, "ip", v.AsString())
				total += dp.Value
			}
		}
	}
	return total
}

func rateLimited(t *testing.T, l httpx.RateLimiter) (http.Handler, *bytes.Buffer, *sdkmetric.ManualReader) {
	t.Helper()
	reader := sdkmetric.NewManualReader()
	prev := otel.GetMeterProvider()
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	t.Cleanup(func() { otel.SetMeterProvider(prev) })
	var logs bytes.Buffer
	mw := httpx.RateLimit(l, "ip", nil, slog.New(slog.NewJSONHandler(&logs, nil)))
	return mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })), &logs, reader
}

func call(h http.Handler) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	r.RemoteAddr = "203.0.113.7:5000"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestRateLimit_Allows(t *testing.T) {
	l := &fakeLimiter{allowed: true}
	h, _, _ := rateLimited(t, l)
	require.Equal(t, http.StatusNoContent, call(h).Code)
	require.Equal(t, []netip.Addr{netip.MustParseAddr("203.0.113.7")}, l.seen)
}

// A connection without an IP (a unix socket, a test) must not share one bucket with every
// other such request: one noisy client would block them all.
func TestRateLimit_SkipsRequestsWithoutIP(t *testing.T) {
	l := &fakeLimiter{allowed: false}
	h, _, _ := rateLimited(t, l)
	r := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	r.RemoteAddr = "@"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	require.Equal(t, http.StatusNoContent, rec.Code)
	require.Empty(t, l.seen)
}

func TestRateLimit_RejectsWith429(t *testing.T) {
	h, logs, reader := rateLimited(t, &fakeLimiter{allowed: false, retryAfter: 1500 * time.Millisecond})
	rec := call(h)
	require.Equal(t, http.StatusTooManyRequests, rec.Code)
	require.Equal(t, "2", rec.Header().Get("Retry-After"))
	var p map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &p))
	require.Equal(t, "rate_limited", p["code"])
	require.Equal(t, int64(1), metricSum(t, reader, "omni.ratelimit.rejected"))
	require.NotContains(t, logs.String(), "203.0.113.7", "the ip is never logged in clear")
}

func TestRateLimit_FailsOpenAndWarnsAtMostOncePerMinute(t *testing.T) {
	h, logs, reader := rateLimited(t, &fakeLimiter{err: errors.New("dial tcp 127.0.0.1:6379: connect: connection refused")})
	for range 5 {
		require.Equal(t, http.StatusNoContent, call(h).Code)
	}
	require.Equal(t, int64(5), metricSum(t, reader, "omni.ratelimit.errors"))
	require.Equal(t, 1, strings.Count(logs.String(), "rate limit unavailable"))
}
