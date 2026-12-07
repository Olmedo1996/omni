package config

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strconv"
	"time"
)

// Spec 0003 configuration: login, email links and SMTP.

// minAuthSecretLen is the minimum AUTH_SECRET length: 32 bytes for HMAC-SHA256.
const minAuthSecretLen = 32

// devAuthSecret is the fixed, known development secret: development sessions survive a
// restart. Never used outside development (production requires AUTH_SECRET).
const devAuthSecret = "omni-development-auth-secret-32b"

// SMTP timeout for one message (spec 0003 plan §5).
const smtpTimeout = 10 * time.Second

// SMTPTLSMode is how the SMTP connection is protected.
type SMTPTLSMode string

// SMTP_TLS values.
const (
	SMTPNone     SMTPTLSMode = "none"     // plain text (Mailpit in development)
	SMTPStartTLS SMTPTLSMode = "starttls" // upgrade with STARTTLS, required
	SMTPTLS      SMTPTLSMode = "tls"      // TLS from the first byte (port 465)
)

// SMTP configures outgoing email.
type SMTP struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
	TLS      SMTPTLSMode
	Timeout  time.Duration
}

// Auth configures login and the email links.
type Auth struct {
	// PublicURL is the dashboard origin: base of the email links and the only Origin
	// allowed by the CSRF check.
	PublicURL *url.URL
	// Secret is the HMAC key of the CSRF token.
	Secret []byte
	// SignupEnabled allows public sign-up.
	SignupEnabled bool
	// TenantCreationEnabled lets people with a session create companies (spec 0004,
	// TENANT_CREATION_ENABLED). Defaults to SignupEnabled.
	TenantCreationEnabled bool
	// HashConcurrency caps the Argon2id hashes computed at once by the process.
	HashConcurrency int
	// DevUserPassword is the password of dev@omni.local. Only set in development.
	DevUserPassword string
}

// PublicOrigin is PublicURL as an Origin header value (scheme://host[:port]).
func (a Auth) PublicOrigin() string {
	if a.PublicURL == nil {
		return ""
	}
	return a.PublicURL.Scheme + "://" + a.PublicURL.Host
}

// SecureCookies reports whether cookies get Secure and the __Host- prefix: always,
// except a dashboard served over plain http (development on localhost).
func (a Auth) SecureCookies() bool { return a.PublicURL == nil || a.PublicURL.Scheme == "https" }

// needsAuth reports whether the role serves the API or sends email.
func (r Role) needsAuth() bool { return r != RoleMigrate && r != RoleCLI }

func loadAuth(cfg *Config, role Role, getenv func(string) string) error {
	strict := cfg.Env == Production && role.needsAuth()
	dev := cfg.Env == Development
	a := Auth{HashConcurrency: 4}

	raw := getenv("APP_PUBLIC_URL")
	if raw == "" && !strict {
		raw = "http://localhost:5173"
	}
	if raw == "" {
		return errors.New("config: APP_PUBLIC_URL is required with APP_ENV=production (base of the email links)")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" {
		return fmt.Errorf("config: APP_PUBLIC_URL %q must be an absolute http(s) URL without path", raw)
	}
	if strict && u.Scheme != "https" && !loopback(u.Hostname()) {
		// Over http the cookies lose Secure and __Host-, and the session travels in clear.
		// Loopback stays allowed: trying a production build on one's own machine.
		return fmt.Errorf("config: APP_PUBLIC_URL %q must use https with APP_ENV=production", raw)
	}
	u.Path = ""
	a.PublicURL = u

	switch secret := getenv("AUTH_SECRET"); {
	case secret == "" && strict:
		return errors.New("config: AUTH_SECRET is required with APP_ENV=production")
	case secret == "" && dev:
		a.Secret = []byte(devAuthSecret)
	case secret == "":
		// APP_ENV=test (or the migrate role): a random key per process, never the public
		// development constant.
		a.Secret = make([]byte, 32)
		if _, err := rand.Read(a.Secret); err != nil {
			return fmt.Errorf("config: AUTH_SECRET: %w", err)
		}
	case len(secret) < minAuthSecretLen:
		return fmt.Errorf("config: AUTH_SECRET must have at least %d characters", minAuthSecretLen)
	default:
		a.Secret = []byte(secret)
	}

	if v := getenv("SIGNUP_ENABLED"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("config: SIGNUP_ENABLED %q is not true or false", v)
		}
		a.SignupEnabled = b
	}
	a.TenantCreationEnabled = a.SignupEnabled
	if v := getenv("TENANT_CREATION_ENABLED"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("config: TENANT_CREATION_ENABLED %q is not true or false", v)
		}
		a.TenantCreationEnabled = b
	}

	if v := getenv("AUTH_HASH_CONCURRENCY"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return fmt.Errorf("config: AUTH_HASH_CONCURRENCY %q is not a number >= 1", v)
		}
		a.HashConcurrency = n
	}

	if dev {
		a.DevUserPassword = getenv("DEV_USER_PASSWORD")
		if a.DevUserPassword == "" {
			a.DevUserPassword = "omni-dev-password"
		}
	}
	cfg.Auth = a
	return loadSMTP(cfg, strict, getenv)
}

func loadSMTP(cfg *Config, strict bool, getenv func(string) string) error {
	s := SMTP{Host: getenv("SMTP_HOST"), Username: getenv("SMTP_USERNAME"), Password: getenv("SMTP_PASSWORD"), From: getenv("SMTP_FROM"), Timeout: smtpTimeout}
	if s.Host == "" && strict {
		return errors.New("config: SMTP_HOST is required with APP_ENV=production")
	}
	if s.From == "" && strict {
		return errors.New("config: SMTP_FROM is required with APP_ENV=production")
	}
	if s.Host == "" {
		s.Host = "localhost" // Mailpit
	}
	if s.From == "" {
		s.From = "omni <no-reply@omni.local>"
	}

	s.TLS = SMTPTLSMode(getenv("SMTP_TLS"))
	switch s.TLS {
	case "":
		s.TLS = SMTPNone
		if strict {
			s.TLS = SMTPStartTLS
		}
	case SMTPNone, SMTPStartTLS, SMTPTLS:
	default:
		return fmt.Errorf("config: SMTP_TLS %q is not one of none, starttls, tls", s.TLS)
	}

	s.Port = map[SMTPTLSMode]int{SMTPNone: 1025, SMTPStartTLS: 587, SMTPTLS: 465}[s.TLS]
	if v := getenv("SMTP_PORT"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p < 1 || p > 65535 {
			return fmt.Errorf("config: SMTP_PORT %q is not a valid port", v)
		}
		s.Port = p
	}
	cfg.SMTP = s
	return nil
}

// loopback reports whether host is localhost or a loopback IP.
func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}
