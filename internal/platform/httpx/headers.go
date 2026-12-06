package httpx

import (
	"net/http"
	"strings"
)

// SecurityHeaders sets Referrer-Policy: no-referrer on every response, so a URL with a
// token never leaks in a Referer, and Cache-Control: no-store on the login and profile
// routes, so no cache keeps a user or a session (spec 0003 §7).
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Referrer-Policy", "no-referrer")
		if p := r.URL.Path; strings.HasPrefix(p, "/api/v1/auth/") || p == "/api/v1/me" || strings.HasPrefix(p, "/api/v1/me/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}
