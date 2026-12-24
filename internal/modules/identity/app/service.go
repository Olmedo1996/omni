package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/id"
)

// Rate limit policies of spec 0003 §5 (the module registers their limits).
const (
	PolicyLoginEmail     = "login_email"
	PolicyLoginIP        = "login_ip"
	PolicySignupIP       = "signup_ip"
	PolicyResendEmail    = "resend_email"
	PolicyResendIP       = "resend_ip"
	PolicyForgotEmail    = "forgot_email"
	PolicyForgotIP       = "forgot_ip"
	PolicyTokenIP        = "token_ip"
	PolicyChangePassword = "change_password_user"
)

// Deps are the ports every use case shares.
type Deps struct {
	Tx         TxRunner
	Users      Users
	Identities Identities
	Sessions   Sessions
	Tokens     Tokens
	Hasher     Hasher
	Limiter    RateLimiter
	Random     RandomTokens
	Enqueuer   Enqueuer
	Mailer     Mailer
	Clock      clock.Clock
	IDs        id.Generator
	Logger     *slog.Logger
	// DummyHash is a hash of a random password: logins of unknown emails verify against
	// it, so they take as long as real ones (no enumeration by timing).
	// A function, so it is computed on the first unknown-email login and building the
	// module (the CLI) costs no Argon2id hash.
	DummyHash func() string
	// SignupEnabled allows public sign-up (SIGNUP_ENABLED).
	SignupEnabled bool
	// PublicURL is the base of the email links (APP_PUBLIC_URL), without trailing slash.
	PublicURL string
	// DevUserPassword is the password of dev@omni.local (development only).
	DevUserPassword string
	// LogKey is the HMAC key of client IPs in security logs.
	LogKey []byte
	// SignupGuard, when set, refuses sign-up for emails whose company requires its own
	// provider (spec 0022). Set once at boot with SetSignupGuard.
	SignupGuard SignupGuard

	// Spec 0036: two-step sign-in. Keyring may be nil (a process without one): setting it
	// up then answers ErrMFAUnavailable. MFAPolicy is set once at boot with SetMFAPolicy.
	MFA       MFAStore
	Keyring   Keyring
	QR        QRRenderer
	MFAPolicy MFAPolicy

	// Spec 0046: passkeys. WebAuthn is nil when the process has no dashboard address: the
	// passkey use cases then answer domain.ErrPasskeysUnavailable.
	Passkeys PasskeyStore
	WebAuthn WebAuthn
}

// SignupGuard reports whether email must sign in through its company's provider.
type SignupGuard func(ctx context.Context, email string) (bool, error)

// SetSignupGuard installs g. Call it at boot, before serving requests.
func (s *Service) SetSignupGuard(g SignupGuard) { s.d.SignupGuard = g }

// Service holds the identity use cases, one file each.
type Service struct {
	d Deps
}

// NewService returns the use cases over d.
func NewService(d Deps) *Service { return &Service{d: d} }

func (s *Service) now() time.Time { return s.d.Clock.Now() }

// global runs fn in a transaction without tenant: identity tables are global.
func (s *Service) global(ctx context.Context, reason string, fn func(ctx context.Context) error) error {
	return s.d.Tx.WithoutTenant(ctx, "identity."+reason, fn)
}

// limit spends one event under every (policy, value) and returns a RateLimitedError with
// the longest wait if any rejects. Empty values are skipped (no client IP).
func (s *Service) limit(ctx context.Context, checks ...[2]string) error {
	var worst time.Duration
	rejected := false
	for _, c := range checks {
		if c[1] == "" {
			continue
		}
		if ok, retry := s.d.Limiter.Allow(ctx, c[0], c[1]); !ok {
			rejected = true
			worst = max(worst, retry)
		}
	}
	if rejected {
		return &domain.RateLimitedError{RetryAfter: worst}
	}
	return nil
}
