package app

import (
	"log/slog"

	"github.com/google/uuid"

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
	Tx           TxRunner
	Tenants      Tenants
	Memberships  Memberships
	Invitations  Invitations
	Installation Installation
	Identity     Identity
	Limiter      RateLimiter
	Enqueuer     Enqueuer
	Mailer       Mailer
	Secrets      Secrets
	Clock        clock.Clock
	IDs          id.Generator
	Logger       *slog.Logger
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

// Actor is the authenticated user of a request and their session.
type Actor struct {
	UserID    uuid.UUID
	SessionID uuid.UUID
}
