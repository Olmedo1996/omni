package httpx

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// ClientIP returns the IP of the client. X-Forwarded-For is only believed when the
// connection comes from a trusted proxy: then it is read from right to left and the
// first address that is not a trusted proxy is the client (entries further left were
// written by the client and can be forged). Without trusted proxies, or when the
// connection is not from one, it is the connection's address.
func ClientIP(r *http.Request, trusted []netip.Prefix) netip.Addr {
	remote := remoteAddr(r)
	if len(trusted) == 0 || !inAny(remote, trusted) {
		return remote
	}
	var hops []string
	for _, h := range r.Header.Values("X-Forwarded-For") {
		hops = append(hops, strings.Split(h, ",")...)
	}
	last := remote
	for i := len(hops) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			// A trusted hop wrote something unparsable: fall back to the connection.
			return remote
		}
		a = a.Unmap()
		if !inAny(a, trusted) {
			return a
		}
		last = a
	}
	return last
}

func remoteAddr(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	a, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}
	}
	return a.Unmap()
}

func inAny(a netip.Addr, prefixes []netip.Prefix) bool {
	for _, p := range prefixes {
		if p.Contains(a) {
			return true
		}
	}
	return false
}
