// Package identity is the public API of the identity module: users, login, sessions,
// email verification and password recovery (spec 0003). Other packages import only this
// package, never domain/, app/ or adapters/.
package identity

import (
	"context"
	"net/http"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/db"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
)

// DevUserEmail is the email of the development user (APP_ENV=development only).
const DevUserEmail = app.DevUserEmail

// RateLimits are the rate limit policies of the module (spec 0003 §5). bootstrap builds
// the keyed limiter with them.
func RateLimits() map[string]ratelimit.Limit {
	return map[string]ratelimit.Limit{
		app.PolicyLoginEmail:     {Rate: 10, Period: 15 * time.Minute},
		app.PolicyLoginIP:        {Rate: 30, Period: 5 * time.Minute},
		app.PolicySignupIP:       {Rate: 5, Period: 30 * time.Minute},
		app.PolicyResendEmail:    {Rate: 5, Period: time.Hour},
		app.PolicyResendIP:       {Rate: 10, Period: 30 * time.Minute},
		app.PolicyForgotEmail:    {Rate: 5, Period: time.Hour},
		app.PolicyForgotIP:       {Rate: 10, Period: 30 * time.Minute},
		app.PolicyTokenIP:        {Rate: 20, Period: 15 * time.Minute},
		app.PolicyChangePassword: {Rate: 5, Period: 15 * time.Minute},
	}
}

// SessionAuthenticator authenticates requests by their session cookie.
type SessionAuthenticator struct{ m *Module }

var _ auth.Authenticator = SessionAuthenticator{}

// authenticateTimeout bounds the session lookup of each request (db.PingTimeout).
const authenticateTimeout = db.PingTimeout

// Authenticate returns the user and session of the cookie; an error only when the
// database fails (the API then answers 503).
func (a SessionAuthenticator) Authenticate(r *http.Request) (auth.Principal, bool, error) {
	// Bounded like the readiness ping: with the database unreachable (packets dropped)
	// every request would otherwise wait for the 5 s connect timeout before its 503.
	ctx, cancel := context.WithTimeout(r.Context(), authenticateTimeout)
	defer cancel()
	got, ok, err := a.m.svc.Authenticate(ctx, a.m.cookies.SessionToken(r))
	if err != nil || !ok {
		return auth.Principal{}, false, err
	}
	return auth.Principal{UserID: got.UserID, SessionID: got.SessionID}, true, nil
}
