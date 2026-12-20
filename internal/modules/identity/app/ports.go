// Package app holds the identity use cases. It knows no infrastructure: repositories,
// hashing, rate limits and jobs are ports implemented in adapters/ and wired in module.go.
package app

import (
	"context"
	"net/netip"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// Users is the user repository. Every method runs in the transaction of ctx.
type Users interface {
	// GetByID and GetByEmail return domain.ErrUserNotFound when there is no such user.
	GetByID(ctx context.Context, id uuid.UUID) (domain.User, error)
	GetByEmail(ctx context.Context, email string) (domain.User, error)
	// InsertIfAbsent creates u unless its email exists; created=false returns the
	// existing user.
	InsertIfAbsent(ctx context.Context, u domain.User, now time.Time) (user domain.User, created bool, err error)
	// UpdateProfile changes name, locale and time zone.
	UpdateProfile(ctx context.Context, u domain.User, now time.Time) (domain.User, error)
	// MarkEmailVerified sets email_verified_at if it was not set.
	MarkEmailVerified(ctx context.Context, id uuid.UUID, now time.Time) error
	// UpsertDevUser creates or returns the verified development user.
	UpsertDevUser(ctx context.Context, u domain.User, now time.Time) (domain.User, error)
	// ListByIDs returns the users of ids that exist, in no particular order.
	ListByIDs(ctx context.Context, ids []uuid.UUID) ([]domain.User, error)
	// InsertVerifiedIfAbsent is InsertIfAbsent with the email confirmed (spec 0022).
	InsertVerifiedIfAbsent(ctx context.Context, u domain.User, now time.Time) (user domain.User, created bool, err error)
}

// LocalIdentity is the email + password login method of a user.
type LocalIdentity struct {
	UserID            uuid.UUID
	PasswordHash      string
	PasswordChangedAt time.Time
}

// Identities is the login methods repository. Every method runs in the transaction of
// ctx.
type Identities interface {
	// GetLocal returns domain.ErrUserNotFound when the user has no local identity.
	GetLocal(ctx context.Context, userID uuid.UUID) (LocalIdentity, error)
	InsertLocal(ctx context.Context, id, userID uuid.UUID, hash string, now time.Time) error
	// LockLocal waits for a concurrent password change (FOR SHARE) and returns the
	// committed password hash.
	LockLocal(ctx context.Context, userID uuid.UUID) (string, error)
	// Rehash replaces oldHash by newHash (same password). false if the hash changed.
	Rehash(ctx context.Context, userID uuid.UUID, oldHash, newHash string, now time.Time) (bool, error)
	// ChangePassword replaces oldHash by newHash. false if the hash changed.
	ChangePassword(ctx context.Context, userID uuid.UUID, oldHash, newHash string, now time.Time) (bool, error)
	// SetPassword sets newHash whatever the current hash (password reset).
	SetPassword(ctx context.Context, userID uuid.UUID, newHash string, now time.Time) error

	// Spec 0022: identities of a company's OIDC provider.

	// GetOIDCUser returns domain.ErrUserNotFound when the subject is not linked.
	GetOIDCUser(ctx context.Context, providerID uuid.UUID, subject string) (uuid.UUID, error)
	// InsertOIDC links subject to userID; false if the subject or the pair was taken.
	InsertOIDC(ctx context.Context, id, userID, providerID uuid.UUID, subject string, now time.Time) (bool, error)
	OIDCSubject(ctx context.Context, userID, providerID uuid.UUID) (string, bool, error)
	CountOIDC(ctx context.Context, providerID uuid.UUID) (int64, error)
	ListOIDCProviders(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
	HasLocal(ctx context.Context, userID uuid.UUID) (bool, error)
	// DeleteLocal removes the password of userID (SSO claim of an unconfirmed account).
	DeleteLocal(ctx context.Context, userID uuid.UUID) error
}

// NewSession is a session to store.
type NewSession struct {
	ID        uuid.UUID
	TokenHash []byte
	UserID    uuid.UUID
	UserAgent string
	IP        netip.Addr
}

// ActiveSession is what authentication needs of a session.
type ActiveSession struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	LastSeenAt time.Time
	// ActiveTenantID is the active company of the session (spec 0004), uuid.Nil if none.
	ActiveTenantID uuid.UUID
	// AuthMethod is domain.AuthLocal or domain.AuthOIDC; AuthTenantID the company whose
	// provider opened an OIDC session; CreatedAt when it was authenticated (spec 0022).
	AuthMethod   string
	AuthTenantID uuid.UUID
	CreatedAt    time.Time
	// MFAEnabled says whether the person has two-step sign-in on (spec 0036).
	MFAEnabled bool
}

// Sessions is the sessions repository. Every method runs in the transaction of ctx.
type Sessions interface {
	Insert(ctx context.Context, s NewSession, now time.Time) error
	// InsertSSO stores a session opened by a company's provider, that company active.
	InsertSSO(ctx context.Context, s NewSession, tenantID, providerID uuid.UUID, now time.Time) error
	// GetActiveByTokenHash returns domain.ErrSessionNotFound for a missing, revoked or
	// expired session.
	GetActiveByTokenHash(ctx context.Context, hash []byte, now time.Time) (ActiveSession, error)
	// Touch sets last_seen_at = now if it is older than domain.SessionTouchEvery.
	Touch(ctx context.Context, id uuid.UUID, now time.Time) error
	// Revoke revokes a session of userID. false if there was none active.
	Revoke(ctx context.Context, id, userID uuid.UUID, now time.Time) (bool, error)
	// RevokeAllExcept revokes every session of userID but keep (uuid.Nil: all).
	RevokeAllExcept(ctx context.Context, userID, keep uuid.UUID, now time.Time) error
	ListActive(ctx context.Context, userID uuid.UUID, now time.Time) ([]domain.Session, error)
	// DeleteExpired applies the retention of spec 0003 §8.
	DeleteExpired(ctx context.Context, now time.Time) (int64, error)
	// SetActiveTenant stores the active company of a session of userID. false if the
	// session is not active.
	SetActiveTenant(ctx context.Context, sessionID, userID, tenantID uuid.UUID) (bool, error)
	// ClearActiveTenant removes tenantID as active company of every session of userID.
	ClearActiveTenant(ctx context.Context, userID, tenantID uuid.UUID) error
}

// Tokens is the one-time tokens repository. Every method runs in the transaction of ctx.
type Tokens interface {
	// Replace spends the unused tokens of purpose and stores a new one.
	Replace(ctx context.Context, id, userID uuid.UUID, purpose domain.TokenPurpose, hash []byte, now time.Time) error
	// Consume marks the token used and returns its user, or domain.ErrInvalidToken.
	Consume(ctx context.Context, hash []byte, purpose domain.TokenPurpose, now time.Time) (uuid.UUID, error)
	// InvalidateUnused spends the unused tokens of purpose.
	InvalidateUnused(ctx context.Context, userID uuid.UUID, purpose domain.TokenPurpose, now time.Time) error
	// DeleteOld applies the retention of spec 0003 §8.
	DeleteOld(ctx context.Context, now time.Time) (int64, error)
}

// Hasher computes and checks password hashes. Both may return domain.ErrBusy.
type Hasher interface {
	Hash(ctx context.Context, password string) (string, error)
	Verify(ctx context.Context, password, hash string) (ok, needsRehash bool, err error)
}

// RateLimiter spends one event of value under a policy (fails open).
type RateLimiter interface {
	Allow(ctx context.Context, policy, value string) (allowed bool, retryAfter time.Duration)
}

// TxRunner opens global transactions (identity tables have no tenant).
type TxRunner interface {
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}

// RandomTokens makes session and link tokens.
type RandomTokens interface {
	// New returns a token to give the user and the hash to store.
	New() (token string, hash []byte, err error)
	// Hash is the stored hash of a token.
	Hash(token string) []byte
}

// EmailKind is a transactional email of the identity module.
type EmailKind string

// Emails of spec 0003.
const (
	EmailVerification  EmailKind = "verification"
	EmailAccountExists EmailKind = "account_exists"
	EmailPasswordReset EmailKind = "password_reset"
	// EmailFinishSignup answers a sign-up on an unconfirmed account: a link to choose
	// the password (a password_reset token), so a pre-registration by someone else
	// never keeps their password (spec 0003 §4).
	EmailFinishSignup EmailKind = "finish_signup"
)

// Enqueuer enqueues the job that sends an email, in the transaction of ctx.
type Enqueuer interface {
	EnqueueEmail(ctx context.Context, kind EmailKind, userID uuid.UUID, locale string) error
}

// Mailer renders and sends one email with a link, in locale.
type Mailer interface {
	Send(ctx context.Context, kind EmailKind, locale string, to domain.User, link string) error
}
