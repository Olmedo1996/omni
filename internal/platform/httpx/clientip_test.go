package httpx_test

import (
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

func TestClientIP(t *testing.T) {
	proxies := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("fd00::/8")}
	tests := []struct {
		name    string
		remote  string
		xff     []string
		trusted []netip.Prefix
		want    string
	}{
		{name: "no trusted proxies: connection ip", remote: "203.0.113.7:5000", want: "203.0.113.7"},
		{name: "forged XFF from a direct client is ignored", remote: "203.0.113.7:5000", xff: []string{"1.2.3.4"}, trusted: proxies, want: "203.0.113.7"},
		{name: "forged XFF without TRUSTED_PROXIES is ignored", remote: "10.0.0.2:5000", xff: []string{"1.2.3.4"}, want: "10.0.0.2"},
		{name: "trusted proxy: client appended by the proxy", remote: "10.0.0.2:5000", xff: []string{"198.51.100.9"}, trusted: proxies, want: "198.51.100.9"},
		{name: "spoofed left entries are skipped", remote: "10.0.0.2:5000", xff: []string{"1.2.3.4, 198.51.100.9"}, trusted: proxies, want: "198.51.100.9"},
		{name: "chain of trusted proxies", remote: "10.0.0.2:5000", xff: []string{"198.51.100.9, 10.1.1.1", "10.2.2.2"}, trusted: proxies, want: "198.51.100.9"},
		{name: "every hop trusted: leftmost", remote: "10.0.0.2:5000", xff: []string{"10.3.3.3, 10.1.1.1"}, trusted: proxies, want: "10.3.3.3"},
		{name: "garbage appended by a trusted hop: connection ip", remote: "10.0.0.2:5000", xff: []string{"198.51.100.9, nonsense"}, trusted: proxies, want: "10.0.0.2"},
		{name: "ipv6", remote: "[2001:db8::1]:443", want: "2001:db8::1"},
		{name: "ipv4-mapped ipv6 is unmapped", remote: "[::ffff:203.0.113.7]:443", want: "203.0.113.7"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/api/v1/me", nil)
			r.RemoteAddr = tt.remote
			for _, v := range tt.xff {
				r.Header.Add("X-Forwarded-For", v)
			}
			require.Equal(t, netip.MustParseAddr(tt.want), httpx.ClientIP(r, tt.trusted))
		})
	}
}
