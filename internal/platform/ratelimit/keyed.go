package ratelimit

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/go-redis/redis_rate/v10"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// Limit allows Rate events per Period, all of them at once if they come together
// (burst = Rate). Period can be minutes or hours (spec 0003 §5).
type Limit struct {
	Rate   int
	Period time.Duration
}

func (l Limit) gcra() redis_rate.Limit {
	return redis_rate.Limit{Rate: l.Rate, Burst: l.Rate, Period: l.Period}
}

// warnEvery bounds the "rate limit unavailable" warning to one per minute.
const warnEvery = time.Minute

// KeyedLimiter limits events per arbitrary key (an email, a user id, an IP) under named
// policies. The key is stored as an HMAC, never in clear.
//
// It fails open: if Valkey is down or slow the event is allowed, omni.ratelimit.errors
// grows and a warning is logged at most once per minute (same behaviour as the general
// limit of spec 0002). Without a Valkey client (development without VALKEY_URL) it
// allows everything.
type KeyedLimiter struct {
	limiter  *redis_rate.Limiter
	key      []byte
	limits   map[string]Limit
	logger   *slog.Logger
	failures metric.Int64Counter
	rejected metric.Int64Counter
	lastWarn atomic.Int64
}

// NewKeyedLimiter returns a limiter of the given policies. rdb may be nil.
func NewKeyedLimiter(rdb *redis.Client, key []byte, limits map[string]Limit, logger *slog.Logger) *KeyedLimiter {
	meter := otel.Meter("github.com/Olmedo1996/omni/internal/platform/ratelimit")
	failures, _ := meter.Int64Counter("omni.ratelimit.errors", metric.WithDescription("Rate limit checks that failed and let the request through."))
	rejected, _ := meter.Int64Counter("omni.ratelimit.rejected", metric.WithDescription("Requests rejected by a rate limit policy."))
	if logger == nil {
		logger = slog.Default()
	}
	l := &KeyedLimiter{key: key, limits: limits, logger: logger, failures: failures, rejected: rejected}
	if rdb != nil {
		l.limiter = redis_rate.NewLimiter(rdb)
	}
	return l
}

// Allow spends one event of value under policy. retryAfter is how long until the next
// one is allowed. It panics on a policy that was not configured (a programming error).
func (l *KeyedLimiter) Allow(ctx context.Context, policy, value string) (allowed bool, retryAfter time.Duration) {
	limit, ok := l.limits[policy]
	if !ok {
		panic(fmt.Sprintf("ratelimit: unknown policy %q", policy))
	}
	if l.limiter == nil {
		return true, 0
	}
	attrs := metric.WithAttributes(attribute.String("policy", policy))
	cctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	res, err := l.limiter.Allow(cctx, HashKey(l.key, policy, value), limit.gcra())
	if err != nil {
		l.failures.Add(ctx, 1, attrs)
		now := time.Now().UnixNano()
		if prev := l.lastWarn.Load(); now-prev >= int64(warnEvery) && l.lastWarn.CompareAndSwap(prev, now) {
			l.logger.WarnContext(ctx, "rate limit unavailable, letting requests through",
				slog.String("policy", policy), slog.String("err", err.Error()))
		}
		return true, 0
	}
	if res.Allowed == 0 {
		l.rejected.Add(ctx, 1, attrs)
		return false, res.RetryAfter
	}
	return true, 0
}

// HashKey is the Valkey key of value in policy: rl:<policy>:<first 32 hex chars of
// HMAC-SHA256(key, value)>.
func HashKey(key []byte, policy, value string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(value))
	return "rl:" + policy + ":" + hex.EncodeToString(mac.Sum(nil))[:32]
}
