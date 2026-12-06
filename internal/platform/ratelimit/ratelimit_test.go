package ratelimit_test

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
)

var key = []byte("0123456789abcdef0123456789abcdef")

func TestKey_HidesIPAndGroupsIPv6By64(t *testing.T) {
	k := ratelimit.Key(key, "ip", netip.MustParseAddr("203.0.113.7"))
	require.True(t, strings.HasPrefix(k, "rl:ip:"))
	require.Len(t, strings.TrimPrefix(k, "rl:ip:"), 32)
	require.NotContains(t, k, "203.0.113.7")
	require.NotContains(t, k, "cb007107", "not even the hex of the address")

	require.NotEqual(t, k, ratelimit.Key(key, "ip", netip.MustParseAddr("203.0.113.8")))
	require.NotEqual(t, k, ratelimit.Key(key, "login", netip.MustParseAddr("203.0.113.7")), "policies do not share counters")
	require.NotEqual(t, k, ratelimit.Key([]byte("another-key-another-key-another-k"), "ip", netip.MustParseAddr("203.0.113.7")))

	a := ratelimit.Key(key, "ip", netip.MustParseAddr("2001:db8:1:2:aaaa::1"))
	b := ratelimit.Key(key, "ip", netip.MustParseAddr("2001:db8:1:2:ffff:ffff:ffff:ffff"))
	c := ratelimit.Key(key, "ip", netip.MustParseAddr("2001:db8:1:3::1"))
	require.Equal(t, a, b, "same /64 shares the limit")
	require.NotEqual(t, a, c)
}
