// Package ratelimit counts requests per client in Valkey with GCRA (a token bucket:
// tokens refill at a fixed rate and each request spends one), shared by every replica.
// The count and the check are one atomic Lua script (redis_rate), so concurrent
// requests never exceed the limit.
//
// The key never holds the IP in clear: it is an HMAC of the IP with a process key
// (RATE_LIMIT_KEY), and IPv6 addresses are grouped by /64, so changing address inside the
// same block does not escape the limit.
package ratelimit

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/netip"
	"time"

	"github.com/go-redis/redis_rate/v10"
	"github.com/redis/go-redis/v9"
)

// Timeout bounds every Valkey call, so a slow or dead Valkey adds at most this much to
// a request before the limiter gives up (and the middleware lets it through).
const Timeout = 100 * time.Millisecond

// NewValkeyClient connects to VALKEY_URL with short timeouts and no retries.
func NewValkeyClient(url string) (*redis.Client, error) {
	opts, err := redis.ParseURL(url)
	if err != nil {
		// The parse error can quote the URL with its password: do not wrap it.
		return nil, fmt.Errorf("ratelimit: invalid VALKEY_URL")
	}
	opts.DialTimeout = Timeout
	opts.ReadTimeout = Timeout
	opts.WriteTimeout = Timeout
	opts.PoolTimeout = Timeout
	opts.MaxRetries = -1
	return redis.NewClient(opts), nil
}

// IPLimiter limits requests per client IP for one policy.
type IPLimiter struct {
	limiter *redis_rate.Limiter
	key     []byte
	policy  string
	limit   redis_rate.Limit
}

// NewIPLimiter allows perMinute requests per minute (bursts up to perMinute) per IP.
func NewIPLimiter(rdb *redis.Client, key []byte, policy string, perMinute int) *IPLimiter {
	return &IPLimiter{limiter: redis_rate.NewLimiter(rdb), key: key, policy: policy, limit: redis_rate.PerMinute(perMinute)}
}

// Allow spends one request of ip. retryAfter is how long until the next one is allowed.
func (l *IPLimiter) Allow(ctx context.Context, ip netip.Addr) (allowed bool, retryAfter time.Duration, err error) {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	res, err := l.limiter.Allow(ctx, Key(l.key, l.policy, ip), l.limit)
	if err != nil {
		return false, 0, fmt.Errorf("ratelimit: %w", err)
	}
	return res.Allowed > 0, res.RetryAfter, nil
}

// Key is the Valkey key of ip in policy: rl:<policy>:<first 32 hex chars of
// HMAC-SHA256(key, ip)>, with IPv6 reduced to its /64.
func Key(key []byte, policy string, ip netip.Addr) string {
	ip = ip.Unmap()
	if ip.Is6() {
		ip = netip.PrefixFrom(ip, 64).Masked().Addr()
	}
	mac := hmac.New(sha256.New, key)
	b, _ := ip.MarshalBinary()
	mac.Write(b)
	return "rl:" + policy + ":" + hex.EncodeToString(mac.Sum(nil))[:32]
}
