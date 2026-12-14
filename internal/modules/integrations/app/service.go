package app

import (
	"io"
	"log/slog"
	"time"

	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	"github.com/Olmedo1996/omni/internal/platform/id"
)

// Purposes bound into the AAD of each encrypted column (ADR-0040).
const (
	purposeCredentials = "credentials"
	purposeWebhook     = "webhook_token"
)

// VerifyTimeout bounds a call to a provider.
const VerifyTimeout = 10 * time.Second

// Deps are the ports of the use cases.
type Deps struct {
	Tx       TxRunner
	Repo     Repository
	Registry *Registry
	Keyring  *credcrypt.Keyring
	Clock    clock.Clock
	IDs      id.Generator
	// Random is the source of webhook tokens (crypto/rand.Reader in production).
	Random io.Reader
	Logger *slog.Logger
	// PublicURL is the public base of the webhook URLs without trailing slash:
	// PUBLIC_BASE_URL when set, APP_PUBLIC_URL otherwise (spec 0021 §5.1).
	PublicURL string
	// Cache keeps provider answers for a short time (spec 0020); nil means no cache.
	Cache Cache
	// Health stores the health of connections, the rotation of webhook tokens and the
	// re-encryption (spec 0023); nil turns those use cases off.
	Health HealthRepository
}

// Service holds the integrations use cases.
type Service struct {
	d      Deps
	health HealthDeps
}

// NewService returns the use cases over d.
func NewService(d Deps) *Service { return &Service{d: d} }

func (s *Service) now() time.Time { return s.d.Clock.Now() }
