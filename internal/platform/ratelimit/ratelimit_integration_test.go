//go:build integration

package ratelimit_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/valkey"

	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
)

// valkeyImage is the same image as docker-compose.yml.
const valkeyImage = "valkey/valkey:9-alpine"

func startValkey(t *testing.T) (*valkey.ValkeyContainer, *redis.Client) {
	t.Helper()
	ctx := context.Background()
	ctr, err := valkey.Run(ctx, valkeyImage)
	testcontainers.CleanupContainer(t, ctr)
	require.NoError(t, err)
	url, err := ctr.ConnectionString(ctx)
	require.NoError(t, err)
	rdb, err := ratelimit.NewValkeyClient(url)
	require.NoError(t, err)
	t.Cleanup(func() { _ = rdb.Close() })
	return ctr, rdb
}

func handler(l httpx.RateLimiter) http.Handler {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	return httpx.RateLimit(l, "ip", nil, slog.New(slog.NewTextHandler(io.Discard, nil)))(ok)
}

func record(h http.Handler, ip string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	r.RemoteAddr = ip + ":40000"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func request(h http.Handler, ip string) int { return record(h, ip).Code }

// Acceptance criterion 8: with the default limit (1200/min, burst 1200) a client gets
// 1200 requests at once and then 429 with Retry-After. GCRA refills continuously (20 per
// second here), so requests made while the loop runs may add a few more.
func TestIPLimit_DefaultLimit(t *testing.T) {
	_, rdb := startValkey(t)
	h := handler(ratelimit.NewIPLimiter(rdb, key, "ip", 1200))
	start := time.Now()
	accepted := 0
	var rec *httptest.ResponseRecorder
	for range 2000 {
		rec = record(h, "203.0.113.7")
		if rec.Code != http.StatusNoContent {
			break
		}
		accepted++
	}
	refilled := int(time.Since(start).Seconds()*20) + 1
	require.Equal(t, http.StatusTooManyRequests, rec.Code)
	require.NotEmpty(t, rec.Header().Get("Retry-After"))
	require.GreaterOrEqual(t, accepted, 1200)
	require.LessOrEqual(t, accepted, 1200+refilled)
	require.Equal(t, http.StatusNoContent, request(h, "203.0.113.8"), "another IP has its own limit")
}

// §6: N concurrent checks of one IP with limit L, from several "replicas" (each with its
// own Valkey client), allow exactly L: the count and the check are one atomic script.
func TestConcurrent_IPLimitIsExact(t *testing.T) {
	ctx := context.Background()
	ctr, rdb := startValkey(t)
	url, err := ctr.ConnectionString(ctx)
	require.NoError(t, err)
	const limit, n, replicas = 25, 100, 4
	limiters := []*ratelimit.IPLimiter{ratelimit.NewIPLimiter(rdb, key, "ip", limit)}
	for range replicas - 1 {
		other, err := ratelimit.NewValkeyClient(url)
		require.NoError(t, err)
		t.Cleanup(func() { _ = other.Close() })
		limiters = append(limiters, ratelimit.NewIPLimiter(other, key, "ip", limit))
	}
	// Warm the connections and the Lua script so the 100 ms budget measures the check.
	for _, l := range limiters {
		_, _, err := l.Allow(ctx, netip.MustParseAddr("192.0.2.1"))
		require.NoError(t, err)
	}

	// A check that exceeds the 100 ms budget (a machine busy with other tests) says
	// nothing about the count: that round is repeated with another address.
	for attempt := range 5 {
		ip := netip.MustParseAddr(fmt.Sprintf("2001:db8:%d::42", attempt))
		var accepted, rejected, failed atomic.Int64
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := range n {
			l := limiters[i%replicas]
			wg.Go(func() {
				<-start
				ok, _, err := l.Allow(ctx, ip)
				switch {
				case err != nil:
					failed.Add(1)
				case ok:
					accepted.Add(1)
				default:
					rejected.Add(1)
				}
			})
		}
		close(start)
		wg.Wait()
		if failed.Load() > 0 {
			t.Logf("attempt %d: %d checks timed out", attempt+1, failed.Load())
			continue
		}
		require.Equal(t, int64(limit), accepted.Load())
		require.Equal(t, int64(n-limit), rejected.Load())
		return
	}
	t.Fatal("Valkey checks timed out in every attempt")
}

// Acceptance criterion 9: with Valkey stopped every request is served, adding < 150 ms.
func TestIPLimit_ValkeyDownFailsOpenFast(t *testing.T) {
	ctx := context.Background()
	ctr, rdb := startValkey(t)
	l := ratelimit.NewIPLimiter(rdb, key, "ip", 1)
	h := handler(l)
	require.Equal(t, http.StatusNoContent, request(h, "203.0.113.7"))
	require.Equal(t, http.StatusTooManyRequests, request(h, "203.0.113.7"))

	stop := time.Duration(0)
	require.NoError(t, ctr.Stop(ctx, &stop))
	for range 5 {
		start := time.Now()
		require.Equal(t, http.StatusNoContent, request(h, "203.0.113.7"))
		require.Less(t, time.Since(start), 150*time.Millisecond)
	}
	_, _, err := l.Allow(ctx, netip.MustParseAddr("203.0.113.7"))
	require.Error(t, err)
}

// The IP is never stored in clear in Valkey.
func TestIPLimit_KeysHideTheIP(t *testing.T) {
	ctx := context.Background()
	_, rdb := startValkey(t)
	h := handler(ratelimit.NewIPLimiter(rdb, key, "ip", 10))
	request(h, "203.0.113.7")
	keys, err := rdb.Keys(ctx, "*").Result()
	require.NoError(t, err)
	require.Len(t, keys, 1)
	require.NotContains(t, keys[0], "203.0.113.7")
	require.Contains(t, keys[0], "rl:ip:")
}

// Spec 0003 §5: a keyed policy allows Rate events per Period and then rejects with a
// retry hint; keys of other values and other policies are independent, and the value
// never appears in Valkey.
func TestKeyedLimiter(t *testing.T) {
	ctx := context.Background()
	_, rdb := startValkey(t)
	l := ratelimit.NewKeyedLimiter(rdb, key, map[string]ratelimit.Limit{
		"login_email": {Rate: 3, Period: 15 * time.Minute},
		"login_ip":    {Rate: 1, Period: 5 * time.Minute},
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))

	for range 3 {
		ok, _ := l.Allow(ctx, "login_email", "ana@example.com")
		require.True(t, ok)
	}
	ok, retry := l.Allow(ctx, "login_email", "ana@example.com")
	require.False(t, ok)
	require.Greater(t, retry, 4*time.Minute, "15 min / 3 = one event every 5 min")

	ok, _ = l.Allow(ctx, "login_email", "bob@example.com")
	require.True(t, ok, "another value")
	ok, _ = l.Allow(ctx, "login_ip", "ana@example.com")
	require.True(t, ok, "another policy")

	keys, err := rdb.Keys(ctx, "*").Result()
	require.NoError(t, err)
	for _, k := range keys {
		require.NotContains(t, k, "example.com")
	}
}

func TestKeyedLimiter_ValkeyDownFailsOpen(t *testing.T) {
	ctx := context.Background()
	ctr, rdb := startValkey(t)
	l := ratelimit.NewKeyedLimiter(rdb, key, map[string]ratelimit.Limit{"p": {Rate: 1, Period: time.Hour}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	require.NoError(t, ctr.Stop(ctx, nil))
	for range 3 {
		ok, _ := l.Allow(ctx, "p", "v")
		require.True(t, ok)
	}
}
