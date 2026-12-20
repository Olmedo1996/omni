// Package app holds the company sign-in use cases (spec 0022). It knows no
// infrastructure: persistence, the provider protocol, DNS, the other modules and
// transactions are ports implemented in adapters/ and wired in the root package.
package app

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/sso/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/id"
)

// Actor is the admin of the request in their active company, and how their session was
// opened.
type Actor struct {
	TenantID uuid.UUID
	UserID   uuid.UUID
	Session  domain.Session
}

// Authorizer checks that the request may manage the company's sign-in
// (auth_settings.manage). Its errors are returned as they come.
type Authorizer interface {
	AuthorizeManage(ctx context.Context) (Actor, error)
	// ActiveMember returns the member of the active company acting in the request (for
	// linking from the profile). Its errors are the platform's, returned as they are.
	ActiveMember(ctx context.Context) (Actor, error)
}

// TxRunner opens transactions (*tx.Runner).
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
	// ForUser runs fn with app.user_id of the principal of ctx (ADR-0037).
	ForUser(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}

// Provider is a row of tenant_auth_providers.
type Provider struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	Kind            domain.Kind
	DisplayName     string
	Issuer          string
	ClientID        string
	SecretEnc       []byte
	SecretKeyID     int16
	SecretUpdatedAt time.Time
	Scopes          []string
	GroupsClaim     string
	HostedDomain    string
	Status          domain.Status
	TestedAt        *time.Time
	Version         int32
	CreatedBy       uuid.UUID
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// EmailDomain is a row of tenant_auth_domains.
type EmailDomain struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	Domain     string
	Token      string
	VerifiedAt *time.Time
	CreatedAt  time.Time
}

// Attempt is a login in flight (sso_login_attempts).
type Attempt struct {
	StateHash   []byte
	TenantID    uuid.UUID
	ProviderID  uuid.UUID
	NonceHash   []byte
	VerifierEnc []byte
	KeyID       int16
	Purpose     domain.Purpose
	UserID      uuid.UUID
	Next        string
	ExpiresAt   time.Time
}

// Repo is the persistence of the module. Every method runs in the transaction of ctx:
// company tables in WithTenant; GetRoute and DeleteExpiredAttempts also WithoutTenant.
type Repo interface {
	InsertProvider(ctx context.Context, p Provider, now time.Time) error
	ListProviders(ctx context.Context, tenantID uuid.UUID) ([]Provider, error)
	// GetProvider returns domain.ErrNotFound when absent.
	GetProvider(ctx context.Context, tenantID, id uuid.UUID) (Provider, error)
	CountProviders(ctx context.Context, tenantID uuid.UUID) (int64, error)
	// UpdateProvider writes p if its Version is still current; ok=false otherwise.
	UpdateProvider(ctx context.Context, p Provider, now time.Time) (version int32, ok bool, err error)
	MarkProviderTested(ctx context.Context, tenantID, id uuid.UUID, now time.Time) error
	DeleteProvider(ctx context.Context, tenantID, id uuid.UUID, version int32) (bool, error)
	CountActiveTestedProviders(ctx context.Context, tenantID uuid.UUID) (int64, error)

	// InsertDomain returns false when the company has the domain already.
	InsertDomain(ctx context.Context, d EmailDomain, now time.Time) (bool, error)
	ListDomains(ctx context.Context, tenantID uuid.UUID) ([]EmailDomain, error)
	GetDomain(ctx context.Context, tenantID, id uuid.UUID) (EmailDomain, error)
	// InsertRoute returns false when the domain is verified already (here or elsewhere).
	InsertRoute(ctx context.Context, domain string, tenantID, domainID uuid.UUID) (bool, error)
	// GetRoute returns the company that verified domain; ok=false if none.
	GetRoute(ctx context.Context, domain string) (tenantID, domainID uuid.UUID, ok bool, err error)
	MarkDomainVerified(ctx context.Context, tenantID, id uuid.UUID, now time.Time) error
	DeleteDomain(ctx context.Context, tenantID, id uuid.UUID) (bool, error)
	CountVerifiedDomains(ctx context.Context, tenantID uuid.UUID) (int64, error)
	DomainVerifiedHere(ctx context.Context, tenantID uuid.UUID, domain string) (bool, error)

	// GetSettings returns domain.DefaultSettings when the company never saved any.
	GetSettings(ctx context.Context, tenantID uuid.UUID) (domain.Settings, error)
	// LockSettings creates the row when missing and locks it until the transaction ends.
	LockSettings(ctx context.Context, tenantID uuid.UUID) (domain.Settings, error)
	// UpdateSettings writes s if s.Version is current; ok=false otherwise.
	UpdateSettings(ctx context.Context, tenantID uuid.UUID, s domain.Settings, now time.Time) (int32, bool, error)
	// MFARequiringTenants lists the person's companies that require two-step sign-in, in
	// tx.ForUser of userID (spec 0036).
	MFARequiringTenants(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)

	InsertAttempt(ctx context.Context, a Attempt, now time.Time) error
	// ConsumeAttempt deletes and returns the unexpired attempt; ok=false if none.
	ConsumeAttempt(ctx context.Context, tenantID uuid.UUID, stateHash []byte, now time.Time) (Attempt, bool, error)
	DeleteExpiredAttempts(ctx context.Context, tenantID uuid.UUID, before time.Time) (int64, error)
	// TenantIDs lists every company (WithoutTenant).
	TenantIDs(ctx context.Context) ([]uuid.UUID, error)

	// StaleSecrets locks up to lim providers whose client secret is sealed with another key
	// than current, skipping rows another transaction holds (spec 0023 §4).
	StaleSecrets(ctx context.Context, tenantID uuid.UUID, current int16, lim int32) ([]StaleSecret, error)
	// ResealSecret writes the secret sealed with keyID; false when the row changed meanwhile.
	ResealSecret(ctx context.Context, tenantID uuid.UUID, r StaleSecret, enc []byte, keyID int16) (bool, error)
}

// StaleSecret is a client secret sealed with an old key.
type StaleSecret struct {
	ID        uuid.UUID
	SecretEnc []byte
	KeyID     int16
	Version   int32
}

// ProviderConfig is what the protocol needs to talk to a provider.
type ProviderConfig struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	RedirectURL  string
	Scopes       []string
	GroupsClaim  string
	// HostedDomain is sent as the hd hint to Google.
	HostedDomain string
}

// Discovery is what "Check connection" shows.
type Discovery struct {
	Issuer                string
	AuthorizationEndpoint string
	TokenEndpoint         string
	KeyCount              int
	SupportsPKCE          bool
}

// Claims are what the module reads from a valid ID token (and userinfo).
type Claims struct {
	Subject string
	Email   string
	// EmailVerified is nil when the provider does not say.
	EmailVerified *bool
	Name          string
	HostedDomain  string
	Locale        string
	Groups        []string
	// Nonce is the token's nonce claim: the use case compares it with the attempt.
	Nonce string
}

// Errors of the OIDC port.
var (
	// ErrProviderUnavailable: the provider did not answer or answered 5xx.
	ErrProviderUnavailable = errors.New("sso: provider unavailable")
	// ErrBlockedAddress: the issuer resolves to a private address (spec 0022 §5.1).
	ErrBlockedAddress = errors.New("sso: provider address not allowed")
)

// ProtocolError is a provider that answered, wrongly: bad discovery, token or claims.
// Reason is safe to show the admin (no token contents).
type ProtocolError struct{ Reason string }

func (e *ProtocolError) Error() string { return "sso: provider protocol error: " + e.Reason }

// OIDC talks to providers. Every call does network I/O: never inside a transaction.
type OIDC interface {
	Discover(ctx context.Context, issuer string) (Discovery, error)
	// AuthURL is the provider's authorization URL with state, nonce and the S256
	// challenge of verifier.
	AuthURL(ctx context.Context, c ProviderConfig, state, nonce, verifier string) (string, error)
	// Exchange trades code for tokens and validates the ID token (signature, issuer,
	// audience and expiry). The caller checks Claims.Nonce.
	Exchange(ctx context.Context, c ProviderConfig, code, verifier string) (Claims, error)
}

// DNS reads TXT records. Network: never inside a transaction.
type DNS interface {
	LookupTXT(ctx context.Context, name string) ([]string, error)
}

// Keyring seals and opens secrets (*credcrypt.Keyring).
type Keyring interface {
	Seal(plaintext, aad []byte) (blob []byte, keyID int16, err error)
	Open(blob, aad []byte, keyID int16) ([]byte, error)
	// CurrentID is the id of the key that seals.
	CurrentID() int16
}

// User is what the module knows of a person.
type User struct {
	ID            uuid.UUID
	Email         string
	EmailVerified bool
}

// NewUser is a person a provider vouched for.
type NewUser struct{ Email, DisplayName, Locale string }

// Client is where a request comes from.
type Client struct {
	UserAgent string
	IP        netip.Addr
}

// Session is a session opened by a provider; the HTTP adapter sets its cookie.
type Session struct {
	ID    uuid.UUID
	Token string
}

// Identity is what the module needs from the identity module. The Tx methods run in
// the transaction of ctx.
type Identity interface {
	OIDCUserTx(ctx context.Context, providerID uuid.UUID, subject string) (uuid.UUID, bool, error)
	UserByEmailTx(ctx context.Context, email string) (User, bool, error)
	// CreateUserTx returns ErrUserRace when the email was taken meanwhile.
	CreateUserTx(ctx context.Context, u NewUser) (uuid.UUID, error)
	ClaimUnconfirmedTx(ctx context.Context, userID uuid.UUID) error
	// LinkTx returns ErrIdentityTaken when the subject belongs to someone else.
	LinkTx(ctx context.Context, userID, providerID uuid.UUID, subject string) error
	OpenSessionTx(ctx context.Context, userID, tenantID, providerID uuid.UUID, c Client) (Session, error)
	CountLinkedTx(ctx context.Context, providerID uuid.UUID) (int64, error)
	// LinksTx returns the providers userID is linked to.
	LinksTx(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
	// MFAEnabledAmongTx returns which of ids have two-step sign-in on (spec 0036).
	MFAEnabledAmongTx(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error)
}

// Errors the Identity and Tenancy adapters translate to.
var (
	ErrUserRace       = errors.New("sso: user created concurrently")
	ErrIdentityTaken  = errors.New("sso: provider account linked to someone else")
	ErrNotProvisioned = errors.New("sso: not provisioned")
)

// Membership is the result of provisioning.
type Membership struct {
	// How is "member", "invited", "auto" or "none".
	How      string
	Role     string
	RoleKept bool
}

// Tenancy is what the module needs from the tenancy module (in the company's tx).
type Tenancy interface {
	ProvisionTx(ctx context.Context, tenantID, userID uuid.UUID, email string, s domain.Settings, mappedRole string) (Membership, error)
	MemberRoleTx(ctx context.Context, tenantID, userID uuid.UUID) (string, bool, error)
	TenantNameTx(ctx context.Context, tenantID uuid.UUID) (string, error)
	MemberIDsTx(ctx context.Context, tenantID uuid.UUID) ([]uuid.UUID, error)
}

// RateLimiter is the keyed limiter of the module's policies.
type RateLimiter interface {
	Allow(ctx context.Context, policy, value string) (allowed bool, retryAfter time.Duration)
}

// Rate limit policies (spec 0022 §7: discover and start answer 429).
const (
	PolicyDiscoverIP = "sso_discover_ip"
	PolicyStartIP    = "sso_start_ip"
)

// Deps are the ports every use case shares.
type Deps struct {
	Auth     Authorizer
	Tx       TxRunner
	Repo     Repo
	OIDC     OIDC
	DNS      DNS
	Keyring  Keyring
	Identity Identity
	Tenancy  Tenancy
	Limiter  RateLimiter
	Clock    clock.Clock
	IDs      id.Generator
	Logger   *slog.Logger
	// PublicURL is APP_PUBLIC_URL without trailing slash: the redirect URI is
	// {PublicURL}/api/v1/auth/sso/callback.
	PublicURL string
	// Development allows http issuers and verifies reserved test domains without DNS.
	Development bool
	// Enabled is SSO_ENABLED.
	Enabled bool
}
