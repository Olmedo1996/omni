package ratelimit_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
)

func TestHashKey_HidesTheValue(t *testing.T) {
	k := ratelimit.HashKey(key, "login_email", "ana@example.com")
	require.Regexp(t, `^rl:login_email:[0-9a-f]{32}$`, k)
	require.NotContains(t, k, "ana")
	require.NotEqual(t, k, ratelimit.HashKey(key, "login_email", "bob@example.com"))
	require.NotEqual(t, k, ratelimit.HashKey([]byte("another-key-another-key-another-"), "login_email", "ana@example.com"))
}

func TestKeyedLimiter_WithoutValkeyAllows(t *testing.T) {
	l := ratelimit.NewKeyedLimiter(nil, key, map[string]ratelimit.Limit{"login_email": {Rate: 1, Period: time.Minute}}, nil)
	for range 3 {
		ok, _ := l.Allow(context.Background(), "login_email", "ana@example.com")
		require.True(t, ok)
	}
}

func TestKeyedLimiter_UnknownPolicyPanics(t *testing.T) {
	l := ratelimit.NewKeyedLimiter(nil, key, nil, nil)
	require.Panics(t, func() { l.Allow(context.Background(), "nope", "x") })
}
