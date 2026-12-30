// Package config loads the process configuration from environment variables.
package config

import (
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	"github.com/Olmedo1996/omni/internal/platform/dbuser"
)

// Env is the deployment environment. Only Development enables developer conveniences
// such as the development authenticator.
type Env string

// Supported environments. A missing APP_ENV means Production (secure by default).
const (
	Development Env = "development"
	Test        Env = "test"
	Production  Env = "production"
)

// Role is the process role, chosen by the subcommand (ADR-0019). It decides which
// variables are required.
type Role string

// Process roles.
const (
	RoleAPI     Role = "api"
	RoleWorker  Role = "worker"
	RoleMigrate Role = "migrate"
	RoleAll     Role = "all"
	// RoleCLI is a one-off admin command (omni tenant create): only DATABASE_URL is
	// required; no HTTP, SMTP, Valkey or AUTH_SECRET, and it never migrates.
	RoleCLI Role = "cli"
)

// ParseRole validates a subcommand name.
func ParseRole(s string) (Role, error) {
	switch r := Role(s); r {
	case RoleAPI, RoleWorker, RoleMigrate, RoleAll:
		return r, nil
	default:
		return "", fmt.Errorf("config: unknown role %q", s)
	}
}

// servesHTTP reports whether the role runs the API (and so the rate limit).
func (r Role) servesHTTP() bool { return r == RoleAPI || r == RoleAll }

// DefaultRateLimitWebhookIPPerMinute is the limit per client IP on the public webhook route
// (spec 0010, hardening). Generous: a provider sends many events from few addresses; it exists to
// cap token probing, which costs one database read per well-formed token.
const DefaultRateLimitWebhookIPPerMinute = 6000

// DefaultRateLimitIPPerMinute is the general limit per client IP (spec 0002 §7).
const DefaultRateLimitIPPerMinute = 1200

// minRateLimitKeyLen is the minimum RATE_LIMIT_KEY length: 32 bytes for HMAC-SHA256.
const minRateLimitKeyLen = 32

// Config is the process configuration.
type Config struct {
	Env Env
	// Keyring encrypts and decrypts the credentials of channel providers (spec 0008).
	// Nil for the migrate and cli roles.
	Keyring *credcrypt.Keyring
	// SimulatorEnabled registers the simulator channel (spec 0009, SIMULATOR_ENABLED).
	// Default: on in development and test, off in production.
	SimulatorEnabled bool
	// HealthChecksEnabled runs the periodic health checks of connections (spec 0023,
	// HEALTH_CHECKS_ENABLED). Default: on.
	HealthChecksEnabled bool
	// WhatsApp configures the WhatsApp Cloud API channel (spec 0020).
	WhatsApp WhatsApp
	// Meta configures the Messenger and Instagram channels (spec 0051).
	Meta Meta
	// Telegram configures the Telegram Bot API channel (spec 0021).
	Telegram Telegram
	// Payments points the payment providers at fakes (spec 0067 part 2).
	Payments Payments
	// Email configures the email channel (spec 0035).
	Email Email
	// SSO configures company sign-in with OpenID Connect (spec 0022).
	SSO SSO
	// AI configures how omni reaches the AI providers of the companies (spec 0040).
	AI AI
	// Webhooks configures the outgoing webhooks of the companies (spec 0043).
	Webhooks Webhooks
	// Widget configures the web chat widget (spec 0028).
	Widget Widget
	// Storage configures attachment files and location maps (spec 0029).
	Storage Storage
	// Notifications configures the delayed email and the browser push (spec 0030).
	Notifications Notifications
	// Ops configures the operator alerts of the installation (spec 0047).
	Ops Ops
	// Audit configures the company audit log (spec 0050).
	Audit Audit
	// SearchTimeout is SEARCH_TIMEOUT, the time limit of one search query (spec 0032; 3 s by
	// default, between 500ms and 30s).
	SearchTimeout time.Duration
	// PublicBaseURL is the public base of the webhook URLs (PUBLIC_BASE_URL, spec 0021): a
	// tunnel to the local backend in development, the public domain in production. Nil
	// means the webhooks hang from APP_PUBLIC_URL. See WebhookBaseURL.
	PublicBaseURL *url.URL
	// DatabaseURL connects as the application user (api, worker, all): a member of
	// omni_app without owner rights, so row level security applies.
	DatabaseURL string
	// MigrationDatabaseURL connects as the owner of the tables (migrate, and the
	// migration step of all).
	MigrationDatabaseURL string
	// AppDBUser and AppDBPassword (APP_DB_USER, APP_DB_PASSWORD; migrate role only): when the
	// password is set, `omni migrate up` creates or updates the application database user
	// after migrating (spec 0025). Empty password: nothing is done.
	AppDBUser     string
	AppDBPassword string
	// APIHost is the listen address. Development defaults to 127.0.0.1 so the development
	// authenticator is never reachable from the network; other environments listen on all
	// interfaces. Containers set API_HOST=0.0.0.0 (compose publishes only on 127.0.0.1).
	APIHost  string
	APIPort  int
	LogLevel slog.Level
	// ValkeyURL holds the rate limit counters. Empty outside production disables the
	// rate limit (with a warning at startup).
	ValkeyURL string
	// RateLimitIPPerMinute is the general limit per client IP; 0 disables it.
	RateLimitIPPerMinute int
	// RateLimitWebhookIPPerMinute is the limit per client IP on POST /webhooks/...; 0 disables it.
	RateLimitWebhookIPPerMinute int
	// RateLimitKey is the HMAC key for client IPs in Valkey. The same on every replica;
	// generated at startup outside production when RATE_LIMIT_KEY is empty.
	RateLimitKey []byte
	// TrustedProxies are the proxies whose X-Forwarded-For is believed.
	TrustedProxies []netip.Prefix
	// Auth configures login and the email links (spec 0003).
	Auth Auth
	// SMTP configures outgoing email (spec 0003).
	SMTP SMTP
}

// IsDevelopment reports whether developer conveniences may be enabled.
func (c Config) IsDevelopment() bool { return c.Env == Development }

// Load reads the configuration of role from the process environment.
func Load(role Role) (Config, error) { return LoadFrom(role, os.Getenv) }

// LoadFrom reads the configuration using getenv, so tests can inject values.
func LoadFrom(role Role, getenv func(string) string) (Config, error) {
	cfg := Config{APIPort: 8080, LogLevel: slog.LevelInfo, RateLimitIPPerMinute: DefaultRateLimitIPPerMinute, RateLimitWebhookIPPerMinute: DefaultRateLimitWebhookIPPerMinute}

	switch v := Env(getenv("APP_ENV")); v {
	case "":
		cfg.Env = Production
	case Development, Test, Production:
		cfg.Env = v
	default:
		return Config{}, fmt.Errorf("config: APP_ENV %q is not one of development, test, production", v)
	}

	cfg.SimulatorEnabled = cfg.Env != Production
	if v := getenv("SIMULATOR_ENABLED"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("config: SIMULATOR_ENABLED %q is not true or false", v)
		}
		cfg.SimulatorEnabled = b
	}

	cfg.HealthChecksEnabled = true
	if v := getenv("HEALTH_CHECKS_ENABLED"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("config: HEALTH_CHECKS_ENABLED %q is not true or false", v)
		}
		cfg.HealthChecksEnabled = b
	}

	cfg.DatabaseURL = getenv("DATABASE_URL")
	cfg.MigrationDatabaseURL = getenv("MIGRATION_DATABASE_URL")
	if role != RoleMigrate && cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("config: DATABASE_URL is required for %q (application database user)", role)
	}
	if (role == RoleMigrate || role == RoleAll) && cfg.MigrationDatabaseURL == "" {
		return Config{}, fmt.Errorf("config: MIGRATION_DATABASE_URL is required for %q (owner of the tables)", role)
	}

	if role == RoleMigrate {
		if err := loadAppDBUser(&cfg, getenv); err != nil {
			return Config{}, err
		}
	}

	cfg.APIHost = getenv("API_HOST")
	if cfg.APIHost == "" && cfg.Env == Development {
		cfg.APIHost = "127.0.0.1"
	}

	if v := getenv("API_PORT"); v != "" {
		port, err := strconv.Atoi(v)
		if err != nil || port < 1 || port > 65535 {
			return Config{}, fmt.Errorf("config: API_PORT %q is not a valid port", v)
		}
		cfg.APIPort = port
	}

	if v := getenv("LOG_LEVEL"); v != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(v)); err != nil {
			return Config{}, fmt.Errorf("config: LOG_LEVEL %q: %w", v, err)
		}
	}

	if err := loadRateLimit(&cfg, role, getenv); err != nil {
		return Config{}, err
	}
	if err := loadAuth(&cfg, role, getenv); err != nil {
		return Config{}, err
	}
	if err := loadEncryption(&cfg, role, getenv); err != nil {
		return Config{}, err
	}
	if err := loadWhatsApp(&cfg, getenv); err != nil {
		return Config{}, err
	}
	if err := loadMeta(&cfg, getenv); err != nil {
		return Config{}, err
	}
	if err := loadPayments(&cfg, getenv); err != nil {
		return Config{}, err
	}
	if err := loadTelegram(&cfg, getenv); err != nil {
		return Config{}, err
	}
	if err := loadEmail(&cfg, getenv); err != nil {
		return Config{}, err
	}
	if err := loadPublicBaseURL(&cfg, getenv); err != nil {
		return Config{}, err
	}
	if err := loadSSO(&cfg, getenv); err != nil {
		return Config{}, err
	}
	if err := loadAI(&cfg, getenv); err != nil {
		return Config{}, err
	}
	if err := loadWebhooks(&cfg, getenv); err != nil {
		return Config{}, err
	}
	if err := loadStorage(&cfg, getenv); err != nil {
		return Config{}, err
	}
	if err := loadWidget(&cfg, getenv); err != nil {
		return Config{}, err
	}
	if err := loadSearch(&cfg, getenv); err != nil {
		return Config{}, err
	}
	if err := loadAudit(&cfg, getenv); err != nil {
		return Config{}, err
	}
	if err := loadNotifications(&cfg, getenv); err != nil {
		return Config{}, err
	}
	if err := loadOps(&cfg, getenv); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Widget configures the web chat widget (spec 0028).
type Widget struct {
	// PublicURL is the origin the widget is served from (WIDGET_PUBLIC_URL): the page in
	// the iframe and its API calls come from it, and the script tag loads from it. It
	// should be its own host (widget.example.com), not the dashboard's. Nil: the widget
	// is not served; `omni config check` warns.
	PublicURL *url.URL
	// AssetsDir holds the built widget (WIDGET_ASSETS_DIR): sdk.js, frame.html and assets/.
	// Empty: the API serves no widget files (development serves them from Vite).
	AssetsDir string
}

// Origin is scheme://host of the widget, or "" when it is not configured.
func (w Widget) Origin() string {
	if w.PublicURL == nil {
		return ""
	}
	return w.PublicURL.Scheme + "://" + w.PublicURL.Host
}

func loadWidget(cfg *Config, getenv func(string) string) error {
	cfg.Widget.AssetsDir = strings.TrimSpace(getenv("WIDGET_ASSETS_DIR"))
	raw := strings.TrimSpace(getenv("WIDGET_PUBLIC_URL"))
	if raw == "" && cfg.Env == Development {
		raw = "http://localhost:5174"
	}
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("config: WIDGET_PUBLIC_URL %q must be an absolute http(s) URL without path", raw)
	}
	if cfg.Env == Production && u.Scheme != "https" {
		return fmt.Errorf("config: WIDGET_PUBLIC_URL %q must use https with APP_ENV=production", raw)
	}
	u.Path = ""
	cfg.Widget.PublicURL = u
	return nil
}

// WebhookBaseURL is the base of the webhook URLs, without trailing slash: PUBLIC_BASE_URL
// when set, APP_PUBLIC_URL otherwise (spec 0021 §5.1).
func (c Config) WebhookBaseURL() string {
	if c.PublicBaseURL != nil {
		return c.PublicBaseURL.String()
	}
	if c.Auth.PublicURL != nil {
		return strings.TrimRight(c.Auth.PublicURL.String(), "/")
	}
	return ""
}

func loadPublicBaseURL(cfg *Config, getenv func(string) string) error {
	raw := strings.TrimSpace(getenv("PUBLIC_BASE_URL"))
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("config: PUBLIC_BASE_URL %q must be an absolute http(s) URL without path", raw)
	}
	if cfg.Env == Production && u.Scheme != "https" {
		return fmt.Errorf("config: PUBLIC_BASE_URL %q must use https with APP_ENV=production", raw)
	}
	u.Path = ""
	cfg.PublicBaseURL = u
	return nil
}

// Telegram configures the Telegram Bot API channel (spec 0021). The token of each bot is
// per connection and typed in the inbox form, never here.
type Telegram struct {
	// Enabled registers the provider (TELEGRAM_ENABLED, default false).
	Enabled bool
	// APIBaseURL replaces https://api.telegram.org (TELEGRAM_API_BASE_URL): only for a fake
	// Telegram in tests and local runs, never accepted in production.
	APIBaseURL string
}

func loadTelegram(cfg *Config, getenv func(string) string) error {
	if v := getenv("TELEGRAM_ENABLED"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("config: TELEGRAM_ENABLED %q is not true or false", v)
		}
		cfg.Telegram.Enabled = b
	}
	if v := strings.TrimSpace(getenv("TELEGRAM_API_BASE_URL")); v != "" {
		if cfg.Env == Production {
			return errors.New("config: TELEGRAM_API_BASE_URL is for tests and cannot be set with APP_ENV=production")
		}
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
			return fmt.Errorf("config: TELEGRAM_API_BASE_URL %q is not an http(s) URL", v)
		}
		cfg.Telegram.APIBaseURL = strings.TrimRight(v, "/")
	}
	return nil
}

// Payments configures the payment providers (spec 0067 part 2, spec 0068). The keys are per
// company and typed in Settings → Catálogo, never here.
type Payments struct {
	// MercadoPagoBaseURL and StripeBaseURL replace https://api.mercadopago.com and
	// https://api.stripe.com (MERCADOPAGO_API_BASE_URL, STRIPE_API_BASE_URL): only for the
	// fake of cmd/fakepay in tests and local runs, never accepted in production.
	MercadoPagoBaseURL string
	StripeBaseURL      string
	// BancardBaseURL, PagoparBaseURL and DlocalGoBaseURL do the same for Bancard, Pagopar and
	// dLocal Go (BANCARD_API_BASE_URL, PAGOPAR_API_BASE_URL, DLOCALGO_API_BASE_URL); the
	// address serves their test keys and Pagopar's payment page too.
	BancardBaseURL  string
	PagoparBaseURL  string
	DlocalGoBaseURL string
}

func loadPayments(cfg *Config, getenv func(string) string) error {
	for _, v := range []struct {
		name string
		dst  *string
	}{{"MERCADOPAGO_API_BASE_URL", &cfg.Payments.MercadoPagoBaseURL}, {"STRIPE_API_BASE_URL", &cfg.Payments.StripeBaseURL},
		{"BANCARD_API_BASE_URL", &cfg.Payments.BancardBaseURL}, {"PAGOPAR_API_BASE_URL", &cfg.Payments.PagoparBaseURL},
		{"DLOCALGO_API_BASE_URL", &cfg.Payments.DlocalGoBaseURL}} {
		raw := strings.TrimSpace(getenv(v.name))
		if raw == "" {
			continue
		}
		if cfg.Env == Production {
			return fmt.Errorf("config: %s is for tests and cannot be set with APP_ENV=production", v.name)
		}
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
			return fmt.Errorf("config: %s %q is not an http(s) URL", v.name, raw)
		}
		*v.dst = strings.TrimRight(raw, "/")
	}
	return nil
}

// Email configures the email channel (spec 0035). Each mailbox's servers and passwords
// are per connection and typed in the inbox form, never here.
type Email struct {
	// Enabled registers the provider (EMAIL_ENABLED, default true): it needs no account of
	// the installation.
	Enabled bool
	// PollInterval is how often each mailbox is read (EMAIL_POLL_INTERVAL, default 60s,
	// 15s to 1h).
	PollInterval time.Duration
	// AllowPrivateNetwork accepts mail servers in a private network and plain connections
	// (EMAIL_ALLOW_PRIVATE_NETWORK, default false): the fake server of local runs, or an
	// on-premises server of a self-hosted installation.
	AllowPrivateNetwork bool
	// OAuth are the installation's Google and Microsoft apps for mailboxes (spec 0044).
	OAuth EmailOAuth
}

// EmailOAuth are the OAuth apps of the installation (spec 0044 §7): a provider without a
// client id is not offered. The DevURL, DevIMAP and DevSMTP fields point both providers at
// the fake mail server, outside production and with private networks allowed only.
type EmailOAuth struct {
	GoogleClientID, GoogleClientSecret       string
	MicrosoftClientID, MicrosoftClientSecret string
	MicrosoftTenant                          string
	DevURL, DevIMAP, DevSMTP                 string
}

func loadEmailOAuth(cfg *Config, getenv func(string) string) error {
	o := &cfg.Email.OAuth
	for name, dst := range map[string]*string{
		"EMAIL_OAUTH_GOOGLE_CLIENT_ID": &o.GoogleClientID, "EMAIL_OAUTH_GOOGLE_CLIENT_SECRET": &o.GoogleClientSecret,
		"EMAIL_OAUTH_MICROSOFT_CLIENT_ID": &o.MicrosoftClientID, "EMAIL_OAUTH_MICROSOFT_CLIENT_SECRET": &o.MicrosoftClientSecret,
		"EMAIL_OAUTH_MICROSOFT_TENANT": &o.MicrosoftTenant, "EMAIL_OAUTH_DEV_URL": &o.DevURL,
		"EMAIL_OAUTH_DEV_IMAP": &o.DevIMAP, "EMAIL_OAUTH_DEV_SMTP": &o.DevSMTP,
	} {
		*dst = strings.TrimSpace(getenv(name))
	}
	for _, p := range [][2]string{{o.GoogleClientID, o.GoogleClientSecret}, {o.MicrosoftClientID, o.MicrosoftClientSecret}} {
		if (p[0] == "") != (p[1] == "") {
			return errors.New("config: an EMAIL_OAUTH_*_CLIENT_ID needs its EMAIL_OAUTH_*_CLIENT_SECRET, and the other way round")
		}
	}
	if o.MicrosoftTenant != "" && !emailOAuthTenant.MatchString(o.MicrosoftTenant) {
		return fmt.Errorf("config: EMAIL_OAUTH_MICROSOFT_TENANT %q is not a tenant id or domain", o.MicrosoftTenant)
	}
	if o.DevURL == "" {
		o.DevIMAP, o.DevSMTP = "", ""
		return nil
	}
	if cfg.Env == Production || !cfg.Email.AllowPrivateNetwork {
		return errors.New("config: EMAIL_OAUTH_DEV_URL is for development only: it needs EMAIL_ALLOW_PRIVATE_NETWORK=true and APP_ENV other than production")
	}
	if u, err := url.Parse(o.DevURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("config: EMAIL_OAUTH_DEV_URL %q must be an absolute http(s) URL", o.DevURL)
	}
	if o.DevIMAP == "" {
		o.DevIMAP = "127.0.0.1:1143"
	}
	if o.DevSMTP == "" {
		o.DevSMTP = "127.0.0.1:2525"
	}
	for name, v := range map[string]string{"EMAIL_OAUTH_DEV_IMAP": o.DevIMAP, "EMAIL_OAUTH_DEV_SMTP": o.DevSMTP} {
		if _, port, err := net.SplitHostPort(v); err != nil || port == "" {
			return fmt.Errorf("config: %s %q must be host:port", name, v)
		}
	}
	return nil
}

var emailOAuthTenant = regexp.MustCompile(`^[A-Za-z0-9.-]{1,100}$`)

func loadEmail(cfg *Config, getenv func(string) string) error {
	cfg.Email = Email{Enabled: true, PollInterval: time.Minute}
	for _, f := range []struct {
		name string
		dst  *bool
	}{{"EMAIL_ENABLED", &cfg.Email.Enabled}, {"EMAIL_ALLOW_PRIVATE_NETWORK", &cfg.Email.AllowPrivateNetwork}} {
		v := strings.TrimSpace(getenv(f.name))
		if v == "" {
			continue
		}
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("config: %s %q is not true or false", f.name, v)
		}
		*f.dst = b
	}
	if v := strings.TrimSpace(getenv("EMAIL_POLL_INTERVAL")); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < 15*time.Second || d > time.Hour {
			return fmt.Errorf("config: EMAIL_POLL_INTERVAL %q is not a duration between 15s and 1h", v)
		}
		cfg.Email.PollInterval = d
	}
	return loadEmailOAuth(cfg, getenv)
}

// AI configures the calls to the AI providers (spec 0040). Each company's providers and keys
// are kept in the database, never here.
type AI struct {
	// AllowPrivateNetwork accepts providers in a private network (AI_ALLOW_PRIVATE_NETWORK,
	// default false): a local Ollama or the fake provider of local runs.
	AllowPrivateNetwork bool
	// Timeout bounds one call (AI_TIMEOUT, default 30s, 5s to 5m).
	Timeout time.Duration
	// ActionsAllowPrivateNetwork lets the assistant's external actions (spec 0064) call http
	// and addresses in a private network (AI_ACTIONS_ALLOW_PRIVATE_NETWORK, default false): a
	// local test server.
	ActionsAllowPrivateNetwork bool
}

// Webhooks configures the outgoing webhooks (spec 0043). Each company's destinations and
// secrets are kept in the database, never here.
type Webhooks struct {
	// AllowPrivateNetwork posts to destinations in a private network
	// (WEBHOOK_ALLOW_PRIVATE_NETWORK, default false): a local receiver in development.
	AllowPrivateNetwork bool
}

func loadWebhooks(cfg *Config, getenv func(string) string) error {
	if v := strings.TrimSpace(getenv("WEBHOOK_ALLOW_PRIVATE_NETWORK")); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("config: WEBHOOK_ALLOW_PRIVATE_NETWORK %q is not true or false", v)
		}
		cfg.Webhooks.AllowPrivateNetwork = b
	}
	return nil
}

func loadAI(cfg *Config, getenv func(string) string) error {
	cfg.AI = AI{Timeout: 30 * time.Second}
	if v := strings.TrimSpace(getenv("AI_ALLOW_PRIVATE_NETWORK")); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("config: AI_ALLOW_PRIVATE_NETWORK %q is not true or false", v)
		}
		cfg.AI.AllowPrivateNetwork = b
	}
	if v := strings.TrimSpace(getenv("AI_ACTIONS_ALLOW_PRIVATE_NETWORK")); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("config: AI_ACTIONS_ALLOW_PRIVATE_NETWORK %q is not true or false", v)
		}
		cfg.AI.ActionsAllowPrivateNetwork = b
	}
	if v := strings.TrimSpace(getenv("AI_TIMEOUT")); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < 5*time.Second || d > 5*time.Minute {
			return fmt.Errorf("config: AI_TIMEOUT %q is not a duration between 5s and 5m", v)
		}
		cfg.AI.Timeout = d
	}
	return nil
}

// WhatsApp configures the WhatsApp Cloud API channel (spec 0020). The account data of each
// number (ids, token, App Secret) is per connection and typed in the inbox form, never here.
type WhatsApp struct {
	// Enabled registers the provider (WHATSAPP_ENABLED, default false).
	Enabled bool
	// GraphAPIVersion is the Graph API version of the whole installation
	// (WHATSAPP_GRAPH_API_VERSION, such as v24.0). Empty uses the version the adapter pins.
	GraphAPIVersion string
	// GraphBaseURL replaces https://graph.facebook.com (WHATSAPP_GRAPH_BASE_URL): only for
	// a fake Meta in tests and local runs, never accepted in production.
	GraphBaseURL string
}

var graphVersion = regexp.MustCompile(`^v[0-9]{1,3}\.[0-9]{1,2}$`)

func loadWhatsApp(cfg *Config, getenv func(string) string) error {
	if v := getenv("WHATSAPP_ENABLED"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("config: WHATSAPP_ENABLED %q is not true or false", v)
		}
		cfg.WhatsApp.Enabled = b
	}
	if v := strings.TrimSpace(getenv("WHATSAPP_GRAPH_API_VERSION")); v != "" {
		if !graphVersion.MatchString(v) {
			return fmt.Errorf("config: WHATSAPP_GRAPH_API_VERSION %q is not like v24.0", v)
		}
		cfg.WhatsApp.GraphAPIVersion = v
	}
	if v := strings.TrimSpace(getenv("WHATSAPP_GRAPH_BASE_URL")); v != "" {
		if cfg.Env == Production {
			return errors.New("config: WHATSAPP_GRAPH_BASE_URL is for tests and cannot be set with APP_ENV=production")
		}
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
			return fmt.Errorf("config: WHATSAPP_GRAPH_BASE_URL %q is not an http(s) URL", v)
		}
		cfg.WhatsApp.GraphBaseURL = strings.TrimRight(v, "/")
	}
	return nil
}

func loadRateLimit(cfg *Config, role Role, getenv func(string) string) error {
	strict := cfg.Env == Production && role.servesHTTP()

	cfg.ValkeyURL = getenv("VALKEY_URL")
	if strict && cfg.ValkeyURL == "" {
		return errors.New("config: VALKEY_URL is required with APP_ENV=production (rate limit counters)")
	}

	if v := getenv("RATE_LIMIT_IP_PER_MINUTE"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return fmt.Errorf("config: RATE_LIMIT_IP_PER_MINUTE %q is not a number >= 0", v)
		}
		cfg.RateLimitIPPerMinute = n
	}

	if v := getenv("RATE_LIMIT_WEBHOOK_IP_PER_MINUTE"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return fmt.Errorf("config: RATE_LIMIT_WEBHOOK_IP_PER_MINUTE %q is not a number >= 0", v)
		}
		cfg.RateLimitWebhookIPPerMinute = n
	}

	switch key := getenv("RATE_LIMIT_KEY"); {
	case key == "" && strict:
		return errors.New("config: RATE_LIMIT_KEY is required with APP_ENV=production (same value on every replica)")
	case key == "":
		cfg.RateLimitKey = make([]byte, minRateLimitKeyLen)
		_, _ = rand.Read(cfg.RateLimitKey) // never fails since Go 1.24
	case len(key) < minRateLimitKeyLen:
		return fmt.Errorf("config: RATE_LIMIT_KEY must have at least %d characters", minRateLimitKeyLen)
	default:
		cfg.RateLimitKey = []byte(key)
	}

	if v := strings.TrimSpace(getenv("TRUSTED_PROXIES")); v != "" {
		for part := range strings.SplitSeq(v, ",") {
			p, err := parsePrefix(strings.TrimSpace(part))
			if err != nil {
				return fmt.Errorf("config: TRUSTED_PROXIES %q: %w", part, err)
			}
			cfg.TrustedProxies = append(cfg.TrustedProxies, p)
		}
	}
	return nil
}

// parsePrefix accepts a CIDR or a single IP (as /32 or /128).
func parsePrefix(s string) (netip.Prefix, error) {
	if !strings.Contains(s, "/") {
		a, err := netip.ParseAddr(s)
		if err != nil {
			return netip.Prefix{}, err
		}
		return netip.PrefixFrom(a, a.BitLen()), nil
	}
	p, err := netip.ParsePrefix(s)
	if err != nil {
		return netip.Prefix{}, err
	}
	return p.Masked(), nil
}

// SSO configures company sign-in with OpenID Connect (spec 0022). Providers, domains and
// methods are per company, in the database; only these switches are per installation.
type SSO struct {
	// Enabled turns the feature on (SSO_ENABLED). Default: on in development and test,
	// off in production until the private beta.
	Enabled bool
	// AllowPrivateNetwork lets providers live in a private network (OIDC_ALLOW_PRIVATE_NETWORK,
	// default false): an on-premises Keycloak or AD FS in a self-hosted installation.
	AllowPrivateNetwork bool
	// DevelopmentRules applies the development rules (http issuers, reserved test domains
	// verified without DNS) outside APP_ENV=development. No variable sets it: only tests
	// do, to run a fake provider on an http test server.
	DevelopmentRules bool
}

func loadSSO(cfg *Config, getenv func(string) string) error {
	cfg.SSO.Enabled = cfg.Env != Production
	for _, f := range []struct {
		name string
		dst  *bool
	}{{"SSO_ENABLED", &cfg.SSO.Enabled}, {"OIDC_ALLOW_PRIVATE_NETWORK", &cfg.SSO.AllowPrivateNetwork}} {
		v := strings.TrimSpace(getenv(f.name))
		if v == "" {
			continue
		}
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("config: %s %q is not true or false", f.name, v)
		}
		*f.dst = b
	}
	return nil
}

// loadAppDBUser reads the application database user that `omni migrate up` ensures.
func loadAppDBUser(cfg *Config, getenv func(string) string) error {
	cfg.AppDBPassword = getenv("APP_DB_PASSWORD")
	if cfg.AppDBPassword == "" {
		return nil
	}
	cfg.AppDBUser = getenv("APP_DB_USER")
	if cfg.AppDBUser == "" {
		cfg.AppDBUser = dbuser.DefaultName
	}
	if err := dbuser.ValidateName(cfg.AppDBUser); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	if cfg.Env == Production && len(cfg.AppDBPassword) < dbuser.MinPasswordLen {
		return fmt.Errorf("config: APP_DB_PASSWORD must have at least %d characters with APP_ENV=production", dbuser.MinPasswordLen)
	}
	return nil
}
