package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/id"
)

// Rate limit policies of spec 0004 (the module registers their limits).
const (
	PolicyCreatePerUser   = "tenancy.create_per_user"
	PolicyInvitePerTenant = "tenancy.invite_per_tenant"
	PolicyInvitationIP    = "tenancy.invitation_ip"
	PolicySetupIP         = "tenancy.setup_ip"
)

// Deps are the ports every use case shares.
type Deps struct {
	Tx          TxRunner
	Tenants     Tenants
	Memberships Memberships
	// CustomRoles are the roles the company made (spec 0056).
	CustomRoles  CustomRoles
	Invitations  Invitations
	Installation Installation
	Identity     Identity
	Limiter      RateLimiter
	Enqueuer     Enqueuer
	Mailer       Mailer
	// HealthEnqueuer and HealthMailer carry the health alert emails (spec 0023).
	HealthEnqueuer HealthAlertEnqueuer
	HealthMailer   HealthMailer
	Secrets        Secrets
	Clock          clock.Clock
	IDs            id.Generator
	Logger         *slog.Logger
	// TenantCreationEnabled lets people with a session create companies.
	TenantCreationEnabled bool
	// SetupSecret is AUTH_SECRET: the installation code is derived from it.
	SetupSecret []byte
	// PublicURL is the base of the links (APP_PUBLIC_URL), without trailing slash.
	PublicURL string
	// LogKey is the HMAC key of client IPs in security logs.
	LogKey []byte
}

// Service holds the tenancy use cases, one file each.
type Service struct {
	d Deps
}

// NewService returns the use cases over d.
func NewService(d Deps) *Service { return &Service{d: d} }

func (s *Service) now() time.Time { return s.d.Clock.Now() }

// limit spends one event under every (policy, value) and returns a RateLimitedError with
// the longest wait if any rejects. An empty value (a client IP that could not be read)
// shares one "unknown" bucket instead of skipping the limit.
func (s *Service) limit(ctx context.Context, checks ...[2]string) error {
	var worst time.Duration
	rejected := false
	for _, c := range checks {
		v := c[1]
		if v == "" {
			v = "unknown"
		}
		if ok, retry := s.d.Limiter.Allow(ctx, c[0], v); !ok {
			rejected = true
			worst = max(worst, retry)
		}
	}
	if rejected {
		return &domain.RateLimitedError{RetryAfter: worst}
	}
	return nil
}

// Actor is the authenticated user of a request and their session.
type Actor struct {
	UserID    uuid.UUID
	SessionID uuid.UUID
}
