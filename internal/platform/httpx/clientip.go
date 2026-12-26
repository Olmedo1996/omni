package httpx

import (
	"context"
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

type clientKey struct{}

// Client is who sent a request, as the audit log keeps it (spec 0050): the address behind
// the trusted proxies and the user agent.
type Client struct {
	IP        netip.Addr
	UserAgent string
}

// ClientInfo stores the Client of each request in its context.
func ClientInfo(trusted []netip.Prefix) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c := Client{IP: ClientIP(r, trusted), UserAgent: r.UserAgent()}
			next.ServeHTTP(w, r.WithContext(WithClient(r.Context(), c)))
		})
	}
}

// WithClient returns a context carrying c.
func WithClient(ctx context.Context, c Client) context.Context {
	return context.WithValue(ctx, clientKey{}, c)
}

// ClientFrom returns the Client stored by ClientInfo, if any.
func ClientFrom(ctx context.Context) (Client, bool) {
	c, ok := ctx.Value(clientKey{}).(Client)
	return c, ok
}
