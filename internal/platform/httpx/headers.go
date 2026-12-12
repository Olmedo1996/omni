package httpx

import (
	"net/http"
	"strings"
)

// noStorePrefixes are the routes never cached: login and profile (spec 0003 §7),
// companies, members, invitations and setup (spec 0004 §7), inboxes and providers (spec 0008:
// the detail carries the webhook URL, a bearer secret) and contacts (spec 0007 §7). An entry
// ending in "/" is a prefix; the others match the path or the path followed by "/".
var noStorePrefixes = []string{"/api/v1/auth/", "/api/v1/me", "/api/v1/tenant", "/api/v1/tenants", "/api/v1/invitations/", "/api/v1/setup", "/api/v1/inboxes", "/api/v1/providers", "/api/v1/contacts"}

func noStore(p string) bool {
	for _, x := range noStorePrefixes {
		if strings.HasSuffix(x, "/") {
			if strings.HasPrefix(p, x) {
				return true
			}
		} else if p == x || strings.HasPrefix(p, x+"/") {
			return true
		}
	}
	return false
}

// SecurityHeaders sets Referrer-Policy: no-referrer on every response, so a URL with a
// token never leaks in a Referer, and Cache-Control: no-store on the routes of
// noStorePrefixes, so no cache keeps a user, a session or a company's members.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Referrer-Policy", "no-referrer")
		if noStore(r.URL.Path) {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}
