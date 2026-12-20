// Package auth resolves who makes a request. Authenticators put a Principal in the
// request context; handlers read it with PrincipalFrom. The session authenticator lives
// in the identity module (spec 0003).
package auth

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// Principal is the authenticated user and the session the request came with.
type Principal struct {
	UserID    uuid.UUID
	SessionID uuid.UUID
	// ActiveTenantID is the active company stored in the session (spec 0004), uuid.Nil
	// when there is none. Not validated: the tenancy middleware checks the membership
	// before putting the tenant in the context.
	ActiveTenantID uuid.UUID
	// AuthMethod is how the session was opened: "local" (password) or "oidc" (a
	// company's provider, spec 0022). AuthTenantID is that company for "oidc", and
	// AuthenticatedAt when the session was opened: the sso module checks them against
	// the company's "SSO only" policy and maximum session age.
	AuthMethod      string
	AuthTenantID    uuid.UUID
	AuthenticatedAt time.Time
	// MFAEnabled says whether the person has two-step sign-in on (spec 0036): a company
	// that requires it denies a password session of someone without it.
	MFAEnabled bool
}

// Authenticator finds the principal of a request. ok=false means "not authenticated";
// the handler decides whether that is a 401. err means it could not tell (the database
// is down): the request is answered 503, never treated as anonymous, so an outage does
// not log everybody out.
type Authenticator interface {
	Authenticate(r *http.Request) (p Principal, ok bool, err error)
}

// Anonymous never authenticates anyone.
type Anonymous struct{}

// Authenticate always reports no principal.
func (Anonymous) Authenticate(*http.Request) (Principal, bool, error) { return Principal{}, false, nil }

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

// Middleware stores the principal found by a in the request context, or answers 503
// service_unavailable when a fails.
func Middleware(a Authenticator, logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok, err := a.Authenticate(r)
			if err != nil {
				httpx.WriteError(w, r, logger, httpx.ServiceUnavailable(err))
				return
			}
			if ok {
				r = r.WithContext(WithPrincipal(r.Context(), p))
			}
			next.ServeHTTP(w, r)
		})
	}
}
