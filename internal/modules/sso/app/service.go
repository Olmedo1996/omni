package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/sso/domain"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
)

// CallbackPath is where providers send people back (the redirect URI to register).
const CallbackPath = "/api/v1/auth/sso/callback"

// Purposes of the credcrypt AAD.
const (
	aadClientSecret = "oidc_client_secret"
	aadPKCE         = "oidc_pkce_verifier"
)

// policyTTL is how long the middleware trusts the settings it read (spec 0022: a change
// reaches open sessions within seconds, without a read per request).
const policyTTL = 10 * time.Second

var meter = otel.Meter("github.com/Olmedo1996/omni/internal/modules/sso")

var (
	loginsTotal, _ = meter.Int64Counter("omni.sso.logins",
		metric.WithDescription("Logins through a company's provider, by result (spec 0022)."))
	provisionedTotal, _ = meter.Int64Counter("omni.sso.provisioned",
		metric.WithDescription("People added by a login through a company's provider, by how."))
	deniedTotal, _ = meter.Int64Counter("omni.sso.denied",
		metric.WithDescription("Requests refused with sso_required."))
)

// Service holds the use cases.
type Service struct {
	d Deps

	mu     sync.Mutex
	policy map[uuid.UUID]cachedSettings
}

type cachedSettings struct {
	s   domain.Settings
	at  time.Time
	has bool // the company has an active tested provider
}

// NewService builds the service.
func NewService(d Deps) *Service {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Service{d: d, policy: map[uuid.UUID]cachedSettings{}}
}

func (s *Service) now() time.Time { return s.d.Clock.Now() }

// Enabled reports SSO_ENABLED.
func (s *Service) Enabled() bool { return s.d.Enabled }

// RedirectURL is the URL to register at the provider.
func (s *Service) RedirectURL() string { return s.d.PublicURL + CallbackPath }

func (s *Service) config(p Provider) (ProviderConfig, error) {
	secret, err := s.openSecret(p)
	if err != nil {
		return ProviderConfig{}, err
	}
	return ProviderConfig{
		Issuer: p.Issuer, ClientID: p.ClientID, ClientSecret: secret, RedirectURL: s.RedirectURL(),
		Scopes: p.Scopes, GroupsClaim: p.GroupsClaim, HostedDomain: p.HostedDomain,
	}, nil
}

func (s *Service) sealSecret(tenantID, providerID uuid.UUID, secret string) ([]byte, int16, error) {
	if s.d.Keyring == nil {
		return nil, 0, domain.ErrKeyringMissing
	}
	return s.d.Keyring.Seal([]byte(secret), credcrypt.AAD(tenantID, providerID, aadClientSecret))
}

func (s *Service) openSecret(p Provider) (string, error) {
	if s.d.Keyring == nil {
		return "", domain.ErrKeyringMissing
	}
	b, err := s.d.Keyring.Open(p.SecretEnc, credcrypt.AAD(p.TenantID, p.ID, aadClientSecret), p.SecretKeyID)
	return string(b), err
}

func (s *Service) limit(ctx context.Context, policy, value string) error {
	if s.d.Limiter == nil {
		return nil
	}
	if value == "" {
		value = "unknown"
	}
	if ok, wait := s.d.Limiter.Allow(ctx, policy, value); !ok {
		return &domain.RateLimitedError{RetryAfter: max(1, int(wait.Seconds()+0.999))}
	}
	return nil
}

// ipKey is the HMAC of a client IP for security logs: never the address itself.
func (s *Service) ipKey(ip string) string {
	if ip == "" || len(s.d.LogKey) == 0 {
		return ""
	}
	m := hmac.New(sha256.New, s.d.LogKey)
	m.Write([]byte(ip))
	return hex.EncodeToString(m.Sum(nil))[:16]
}

// event writes a security log entry (spec 0022 §7). Only ids, codes and results: never
// emails, tokens, claims or secrets.
func (s *Service) event(ctx context.Context, name, result string, attrs ...slog.Attr) {
	all := append([]slog.Attr{slog.String("event", name), slog.String("result", result)}, attrs...)
	s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "security event", all...)
}

func uid(k string, v uuid.UUID) slog.Attr { return slog.String(k, v.String()) }

func count(ctx context.Context, c metric.Int64Counter, attrs ...attribute.KeyValue) {
	c.Add(ctx, 1, metric.WithAttributes(attrs...))
}

// forget drops the cached settings of a company after a change in this process.
func (s *Service) forget(tenantID uuid.UUID) {
	s.mu.Lock()
	delete(s.policy, tenantID)
	s.mu.Unlock()
}
