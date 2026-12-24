// Package csrf protects the cookie-authenticated API against cross-site request forgery
// (spec 0003 §5): another site making the browser send a request to omni with the
// user's cookie.
//
// Two checks on every request that changes data (POST, PUT, PATCH, DELETE):
//   - Origin: it must be APP_PUBLIC_URL; without an Origin header, Sec-Fetch-Site must be
//     same-origin. Browsers set both headers and a page cannot fake them.
//   - Signed double submit, only for requests with a session on non-public routes: the
//     X-CSRF-Token header must be Token(secret, session id). The token travels in a
//     cookie that only JavaScript of our own origin can read and copy into the header.
package csrf

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// HeaderName is the request header that carries the token.
const HeaderName = "X-CSRF-Token"

// Code is the problem code of a failed check.
const Code = "csrf_failed"

// Token is HMAC-SHA256(secret, session id) in base64url without padding.
func Token(secret []byte, sessionID uuid.UUID) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write(sessionID[:])
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Protect returns the middleware. allowedOrigin is scheme://host[:port] of the dashboard.
// public reports routes that only need the Origin check (login, sign-up and the email
// links): someone with a valid session who lost the CSRF cookie can still log in again.
// It must run after auth.Middleware, which puts the session in the context.
func Protect(secret []byte, allowedOrigin string, public func(*http.Request) bool, logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !changesData(r.Method) {
				next.ServeHTTP(w, r)
				return
			}
			// Spec 0043: an API key travels in a header a browser never adds by itself, so
			// another site cannot make a browser send it: neither check applies.
			if p, ok := auth.PrincipalFrom(r.Context()); ok && p.IsAPIKey() {
				next.ServeHTTP(w, r)
				return
			}
			if !sameOrigin(r, allowedOrigin) {
				httpx.WriteError(w, r, logger, httpx.NewError(http.StatusForbidden, Code, "Origin is not allowed."))
				return
			}
			if p, ok := auth.PrincipalFrom(r.Context()); ok && p.SessionID != uuid.Nil && !public(r) {
				want := Token(secret, p.SessionID)
				if !hmac.Equal([]byte(r.Header.Get(HeaderName)), []byte(want)) {
					httpx.WriteError(w, r, logger, httpx.NewError(http.StatusForbidden, Code, "Missing or invalid X-CSRF-Token."))
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func changesData(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return false
	default:
		return true
	}
}

func sameOrigin(r *http.Request, allowed string) bool {
	if o := r.Header.Get("Origin"); o != "" {
		return o == allowed
	}
	return r.Header.Get("Sec-Fetch-Site") == "same-origin"
}
