package httpx

import (
	"context"
	"log/slog"
	"net/http"
	"net/netip"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// RateLimiter decides whether a client IP may make one more request.
type RateLimiter interface {
	Allow(ctx context.Context, ip netip.Addr) (allowed bool, retryAfter time.Duration, err error)
}

// rateLimitWarnEvery bounds the "rate limit unavailable" warning to one per minute.
const rateLimitWarnEvery = time.Minute

// RateLimit rejects with 429 rate_limited (and Retry-After) the requests of a client IP
// over the limit of policy. If the limiter fails (Valkey down or slow) the request goes
// through (fail-open), omni.ratelimit.errors grows and a warning is logged at most once
// per minute. The client IP is never logged. Requests without a client IP are not
// limited.
func RateLimit(l RateLimiter, policy string, trusted []netip.Prefix, logger *slog.Logger) func(http.Handler) http.Handler {
	meter := otel.Meter("github.com/Olmedo1996/omni/internal/platform/httpx")
	rejected, _ := meter.Int64Counter("omni.ratelimit.rejected", metric.WithDescription("Requests rejected by a rate limit policy."))
	failures, _ := meter.Int64Counter("omni.ratelimit.errors", metric.WithDescription("Rate limit checks that failed and let the request through."))
	attrs := metric.WithAttributes(attribute.String("policy", policy))
	var lastWarn atomic.Int64

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			ip := ClientIP(r, trusted)
			if !ip.IsValid() {
				// No IP (unix socket): limiting would put every such request in one bucket.
				next.ServeHTTP(w, r)
				return
			}
			allowed, retryAfter, err := l.Allow(ctx, ip)
			if err != nil {
				failures.Add(ctx, 1, attrs)
				now := time.Now().UnixNano()
				if prev := lastWarn.Load(); now-prev >= int64(rateLimitWarnEvery) && lastWarn.CompareAndSwap(prev, now) {
					logger.WarnContext(ctx, "rate limit unavailable, letting requests through",
						slog.String("policy", policy), slog.String("err", err.Error()))
				}
				next.ServeHTTP(w, r)
				return
			}
			if !allowed {
				rejected.Add(ctx, 1, attrs)
				WriteError(w, r, logger, RateLimited(retryAfter))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
