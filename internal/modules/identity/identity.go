// Package identity is the public API of the identity module: users, login, sessions,
// email verification and password recovery (spec 0003). Other packages import only this
// package, never domain/, app/ or adapters/.
package identity

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/db"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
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
		app.PolicyMFAVerifyIP:    {Rate: 10, Period: time.Minute},
		app.PolicyMFAProfileUser: {Rate: 5, Period: time.Minute},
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
	return auth.Principal{
		UserID: got.UserID, SessionID: got.SessionID, ActiveTenantID: got.ActiveTenantID,
		AuthMethod: got.AuthMethod, AuthTenantID: got.AuthTenantID, AuthenticatedAt: got.AuthenticatedAt,
		MFAEnabled: got.MFAEnabled,
	}, true, nil
}

// ---- API for the tenancy module (spec 0004) ----
//
// The methods ending in Tx run in the transaction of ctx and never open their own:
// identity tables are global, so they work inside the caller's tx.WithTenant.

// Errors of the tenancy API. Validation errors are *ValidationError (422 with the field
// codes of spec 0003).
var (
	// ErrAccountExists: an account with that email exists (409 account_exists).
	ErrAccountExists = domain.ErrAccountExists
	// ErrBusy: too many password hashes in progress (503).
	ErrBusy = domain.ErrBusy
	// ErrSessionNotFound: the session is no longer active.
	ErrSessionNotFound = domain.ErrSessionNotFound
	// ErrIdentityTaken: the provider account is linked to someone else (spec 0022).
	ErrIdentityTaken = domain.ErrIdentityTaken
)

// Ways a session is authenticated (auth.Principal.AuthMethod).
const (
	AuthLocal = domain.AuthLocal
	AuthOIDC  = domain.AuthOIDC
)

// ValidationError lists invalid fields.
type ValidationError = domain.ValidationError

// FieldError is one invalid field of a ValidationError.
type FieldError = domain.FieldError

// PreparedPassword is a checked and hashed password (PreparePassword).
type PreparedPassword = app.PreparedPassword

// NewUser is a user to create from /setup or an invitation.
type NewUser = app.NewUser

// AccountState says whether an account exists for an email and is confirmed.
type AccountState = app.AccountState

// Account states.
const (
	AccountNone       = app.AccountNone
	AccountUnverified = app.AccountUnverified
	AccountVerified   = app.AccountVerified
)

// UserSummary is what other modules may know of a user.
type UserSummary struct {
	ID            uuid.UUID
	Email         string
	DisplayName   string
	Locale        string
	TimeZone      string
	EmailVerified bool
}

// PreparePassword checks password with the policy of spec 0003 (email may be empty when
// not known yet) and hashes it. Call it outside any transaction.
func (m *Module) PreparePassword(ctx context.Context, email, password string) (PreparedPassword, error) {
	return m.svc.PreparePassword(ctx, email, password)
}

// CreateUserTx creates a confirmed user with a local identity; an existing email returns
// ErrAccountExists.
func (m *Module) CreateUserTx(ctx context.Context, u NewUser, p PreparedPassword) (uuid.UUID, error) {
	return m.svc.CreateUserTx(ctx, u, p)
}

// CreateOrClaimUserTx is CreateUserTx that also claims an unconfirmed account (new
// password, confirmed, sessions revoked). A confirmed one returns ErrAccountExists.
func (m *Module) CreateOrClaimUserTx(ctx context.Context, u NewUser, p PreparedPassword) (uuid.UUID, error) {
	return m.svc.CreateOrClaimUserTx(ctx, u, p)
}

// AccountState runs in its own global transaction.
func (m *Module) AccountState(ctx context.Context, email string) (AccountState, error) {
	return m.svc.AccountState(ctx, email)
}

// UsersByIDsTx returns the existing users of ids.
func (m *Module) UsersByIDsTx(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]UserSummary, error) {
	users, err := m.svc.UsersByIDsTx(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]UserSummary, len(users))
	for id, u := range users {
		out[id] = UserSummary{ID: u.ID, Email: u.Email, DisplayName: u.DisplayName, Locale: u.Locale, TimeZone: u.TimeZone, EmailVerified: u.EmailVerified}
	}
	return out, nil
}

// UserIDByEmailTx returns the id of the user with that email, if any.
func (m *Module) UserIDByEmailTx(ctx context.Context, email string) (uuid.UUID, bool, error) {
	return m.svc.UserIDByEmailTx(ctx, email)
}

// SetActiveTenantTx stores the active company of a session (membership already checked).
func (m *Module) SetActiveTenantTx(ctx context.Context, sessionID, userID, tenantID uuid.UUID) error {
	return m.svc.SetActiveTenantTx(ctx, sessionID, userID, tenantID)
}

// ClearActiveTenantTx removes tenantID from every session of userID.
func (m *Module) ClearActiveTenantTx(ctx context.Context, userID, tenantID uuid.UUID) error {
	return m.svc.ClearActiveTenantTx(ctx, userID, tenantID)
}

// ---- API for the sso module (spec 0022) ----

// SSOUser is a person a company's provider vouches for.
type SSOUser = app.SSOUser

// Client is where a request comes from (user agent and IP for the session list).
type Client = app.Client

// SSOSession is a session opened by a company's provider.
type SSOSession = app.SSOSession

// SignupGuard reports whether an email must sign in through its company's provider.
type SignupGuard = app.SignupGuard

// SetSignupGuard makes sign-up answer 409 sso_required for the emails g reports. Call it
// at boot.
func (m *Module) SetSignupGuard(g SignupGuard) { m.svc.SetSignupGuard(g) }

// ClientOf returns the user agent and the client IP of r, behind the trusted proxies.
func (m *Module) ClientOf(r *http.Request) Client {
	return Client{UserAgent: r.UserAgent(), IP: httpx.ClientIP(r, m.deps.TrustedProxies)}
}

// SetSessionCookie gives the browser the session token and its CSRF cookie.
func (m *Module) SetSessionCookie(w http.ResponseWriter, s SSOSession) {
	m.cookies.SetSession(w, s.Token, s.SessionID)
}

// OIDCUserTx returns the user linked to subject at providerID.
func (m *Module) OIDCUserTx(ctx context.Context, providerID uuid.UUID, subject string) (uuid.UUID, bool, error) {
	return m.svc.OIDCUserTx(ctx, providerID, subject)
}

// UserByEmailTx returns the user with email, if any.
func (m *Module) UserByEmailTx(ctx context.Context, email string) (UserSummary, bool, error) {
	u, ok, err := m.svc.UserByEmailTx(ctx, email)
	if err != nil || !ok {
		return UserSummary{}, ok, err
	}
	return UserSummary{ID: u.ID, Email: u.Email, DisplayName: u.DisplayName, Locale: u.Locale, TimeZone: u.TimeZone, EmailVerified: u.EmailVerified}, true, nil
}

// CreateSSOUserTx creates a confirmed user without password; ErrAccountExists if the
// email was taken meanwhile.
func (m *Module) CreateSSOUserTx(ctx context.Context, u SSOUser) (uuid.UUID, error) {
	return m.svc.CreateSSOUserTx(ctx, u)
}

// CreateServiceUserTx creates the account a company API key acts as (spec 0043), in the
// transaction of ctx: no password, no sign-in, named displayName.
func (m *Module) CreateServiceUserTx(ctx context.Context, keyID uuid.UUID, displayName string) (uuid.UUID, error) {
	return m.svc.CreateServiceUserTx(ctx, keyID, displayName)
}

// ClaimUnconfirmedForSSOTx confirms an unconfirmed account and removes the password,
// sessions and reset links whoever registered it had.
func (m *Module) ClaimUnconfirmedForSSOTx(ctx context.Context, userID uuid.UUID) error {
	return m.svc.ClaimUnconfirmedForSSOTx(ctx, userID)
}

// LinkOIDCTx links subject at providerID to userID; ErrIdentityTaken if it cannot.
func (m *Module) LinkOIDCTx(ctx context.Context, userID, providerID uuid.UUID, subject string) error {
	return m.svc.LinkOIDCTx(ctx, userID, providerID, subject)
}

// OpenSSOSessionTx opens a session with tenantID active, authenticated by providerID.
func (m *Module) OpenSSOSessionTx(ctx context.Context, userID, tenantID, providerID uuid.UUID, c Client) (SSOSession, error) {
	return m.svc.OpenSSOSessionTx(ctx, userID, tenantID, providerID, c)
}

// OIDCLinksTx returns the providers a user is linked to and whether it has a password.
func (m *Module) OIDCLinksTx(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, bool, error) {
	return m.svc.OIDCLinksTx(ctx, userID)
}

// CountOIDCTx counts the people linked to providerID.
func (m *Module) CountOIDCTx(ctx context.Context, providerID uuid.UUID) (int64, error) {
	return m.svc.CountOIDCTx(ctx, providerID)
}

// ---- Spec 0036: two-step sign-in ----

// MFAPolicy returns the companies of a person that require two-step sign-in. It opens its
// own transaction.
type MFAPolicy = app.MFAPolicy

// ErrMFAOtherCompanies means an admin cannot reset the two-step sign-in of someone who belongs
// to other companies (409 mfa_other_companies).
var ErrMFAOtherCompanies = domain.ErrMFAOtherCompanies

// ErrUserNotFound means there is no such account.
var ErrUserNotFound = domain.ErrUserNotFound

// SetMFAPolicy makes the login ask companies whether they require two-step sign-in (the
// sso module). Call it at boot.
func (m *Module) SetMFAPolicy(p MFAPolicy) { m.svc.SetMFAPolicy(p) }

// MFAEnabledAmongTx returns which of ids have two-step sign-in on.
func (m *Module) MFAEnabledAmongTx(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	return m.svc.MFAEnabledAmongTx(ctx, ids)
}

// ResetMFA turns two-step sign-in off for userID, closes their sessions and emails them, in
// its own global transaction. false if they had none. The caller checked the admin and the
// membership.
func (m *Module) ResetMFA(ctx context.Context, userID uuid.UUID) (bool, error) {
	return m.svc.ResetMFA(ctx, userID)
}

// ResetMFAByEmail is ResetMFATx for the operator's command line (omni mfa reset).
func (m *Module) ResetMFAByEmail(ctx context.Context, email string) (bool, error) {
	return m.svc.ResetMFAByEmail(ctx, email)
}
