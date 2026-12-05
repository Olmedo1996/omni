// Package auth resolves who makes a request. Authenticators put a Principal in the
// request context; handlers read it with PrincipalFrom. Spec 0003 adds the session
// authenticator; until then only Anonymous and the development authenticator exist.
package auth

import (
	"context"
	"net/http"

	"github.com/google/uuid"
)

// Principal is the authenticated user.
type Principal struct {
	UserID uuid.UUID
}

// Authenticator finds the principal of a request. ok=false means "not authenticated";
// the handler decides whether that is a 401.
type Authenticator interface {
	Authenticate(r *http.Request) (p Principal, ok bool)
}

// Anonymous never authenticates anyone. It is the authenticator outside development.
type Anonymous struct{}

// Authenticate always reports no principal.
func (Anonymous) Authenticate(*http.Request) (Principal, bool) { return Principal{}, false }

type principalKey struct{}

// WithPrincipal returns a context carrying p.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// PrincipalFrom returns the principal of the request, if any.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}

// Middleware stores the principal found by a in the request context.
func Middleware(a Authenticator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if p, ok := a.Authenticate(r); ok {
				r = r.WithContext(WithPrincipal(r.Context(), p))
			}
			next.ServeHTTP(w, r)
		})
	}
}
