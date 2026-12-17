package domain

import (
	"errors"
	"net"
	"net/url"
	"slices"
	"strings"
)

var errDomain = errors.New("webchat: invalid domain")

// NormalizeDomains lower-cases and checks a list of sites: hosts such as "example.com",
// with an optional wildcard at the start only ("*.example.com"), no scheme, port or path.
// Duplicates are dropped. An empty list means any site (spec 0028 §5).
func NormalizeDomains(in []string) ([]string, error) {
	if len(in) > MaxDomains {
		return nil, errDomain
	}
	out := make([]string, 0, len(in))
	for _, raw := range in {
		d := strings.ToLower(strings.TrimSpace(raw))
		host := strings.TrimPrefix(d, "*.")
		if !validHost(host) {
			return nil, errDomain
		}
		if !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	return out, nil
}

func validHost(h string) bool {
	if h == "" || len(h) > 253 {
		return false
	}
	if h == "localhost" || net.ParseIP(h) != nil {
		return true
	}
	labels := strings.Split(h, ".")
	if len(labels) < 2 {
		return false
	}
	for _, l := range labels {
		if l == "" || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return false
		}
		for _, c := range l {
			if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
				return false
			}
		}
	}
	return true
}

// OriginHost returns the host of an Origin header ("https://shop.example.com:8443" gives
// "shop.example.com"). Only http and https origins count; "null" and anything else is
// rejected.
func OriginHost(origin string) (string, bool) {
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Path != "" || u.User != nil {
		return "", false
	}
	return strings.ToLower(u.Hostname()), true
}

// AllowedOrigin reports whether an Origin header is one of the sites. An empty list allows
// any http or https origin. "*.example.com" covers the subdomains of example.com, not
// example.com itself.
func AllowedOrigin(domains []string, origin string) bool {
	host, ok := OriginHost(origin)
	if !ok {
		return false
	}
	if len(domains) == 0 {
		return true
	}
	for _, d := range domains {
		if rest, wild := strings.CutPrefix(d, "*."); wild {
			if strings.HasSuffix(host, "."+rest) {
				return true
			}
			continue
		}
		if host == d {
			return true
		}
	}
	return false
}

// FrameAncestors is the CSP frame-ancestors source list of the sites, on any port like
// AllowedOrigin: any https or http page when the list is empty.
func FrameAncestors(domains []string) string {
	if len(domains) == 0 {
		return "https: http:"
	}
	parts := make([]string, 0, 2*len(domains))
	for _, d := range domains {
		parts = append(parts, "https://"+d+":*", "http://"+d+":*")
	}
	return strings.Join(parts, " ")
}
