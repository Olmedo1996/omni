// Package email is the IMAP/SMTP email channel (spec 0035): the provider that checks a
// mailbox's IMAP and SMTP logins, the reader that fetches new mail by UID without marking it
// read, the parser that turns a raw message into an inbound event (text without the quoted
// part, sanitized HTML, thread headers, attachments) and the sender that answers with the
// thread headers a mail program needs. Only bootstrap imports it (ADR-0007).
package email

import (
	"context"
	"errors"
	"fmt"
	"net"
	netmail "net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

// Key is the provider key.
const Key = "email"

// Field keys. Everything but the passwords is config, so it may be shown.
const (
	FieldAddress      = "address"
	FieldIMAPHost     = "imap_host"
	FieldIMAPPort     = "imap_port"
	FieldIMAPSecurity = "imap_security"
	FieldIMAPUsername = "imap_username"
	FieldIMAPPassword = "imap_password"
	FieldSMTPHost     = "smtp_host"
	FieldSMTPPort     = "smtp_port"
	FieldSMTPSecurity = "smtp_security"
	FieldSMTPUsername = "smtp_username"
	FieldSMTPPassword = "smtp_password"
	// FieldImportDays is how many days back the first reading goes: "0" (only mail that
	// arrives after connecting) or "7" (§15 P3).
	FieldImportDays = "import_days"
	// FieldAuth is how omni logs in (spec 0044): AuthPassword (empty too), AuthGoogle or
	// AuthMicrosoft. With OAuth the servers are the provider's and the credentials are its
	// tokens, never a password.
	FieldAuth = "auth"
	// FieldOAuthRefresh, FieldOAuthAccess and FieldOAuthExpiry are the OAuth tokens and the
	// unix second the access token expires at.
	FieldOAuthRefresh = "oauth_refresh_token"
	FieldOAuthAccess  = "oauth_access_token"
	FieldOAuthExpiry  = "oauth_expires_at"
)

// Ways to log in (FieldAuth).
const (
	AuthPassword  = "password"
	AuthGoogle    = "google"
	AuthMicrosoft = "microsoft"
)

// IsOAuth reports whether auth is one of the OAuth providers.
func IsOAuth(auth string) bool { return auth == AuthGoogle || auth == AuthMicrosoft }

// Security of a connection to a mail server.
const (
	SecurityTLS      = "tls"      // implicit TLS (993, 465)
	SecurityStartTLS = "starttls" // plain, then STARTTLS (143, 587)
	SecurityNone     = "none"     // no TLS: only with private networks allowed (development)
)

// Limits.
const (
	MaxHostLen      = 253
	MaxUsernameLen  = 320
	MaxAddressLen   = 254
	DefaultTimeout  = 30 * time.Second
	MaxImportDays   = 7
	MaxMessageBytes = 30 << 20 // a raw message larger than this is not downloaded
	// MaxFileBytes is the largest attachment sent; most providers refuse mail over 25 MB.
	MaxFileBytes = 20 << 20
)

// Codes of a *integrations.RejectedError from Verify (spec 0035 §7).
const (
	RejectIMAPLogin       = "imap_login_failed"
	RejectSMTPLogin       = "smtp_login_failed"
	RejectIMAPUnreachable = "imap_unreachable"
	RejectSMTPUnreachable = "smtp_unreachable"
	RejectPrivateNetwork  = "private_network"
	RejectInsecure        = "insecure_connection"
)

var hostname = regexp.MustCompile(`^(?i:[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)(\.(?i:[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?))*$`)

// Provider is email as an integrations.Provider.
type Provider struct {
	Net Network
	// OAuth are the mail servers of each OAuth provider this installation offers (spec
	// 0044): a mailbox with such an auth always uses them, whatever its config says. A
	// provider missing here is refused.
	OAuth map[string]OAuthServers
	// Tokens renews the token of an OAuth mailbox before a health check.
	Tokens Tokens
}

// Tokens renews the OAuth access token of a stored mailbox connection before it is used
// (spec 0044): it returns the credentials to use, renewed and saved when the access
// token was about to expire, or as they are. ErrLoginFailed when the provider refused the
// grant. It uses the network and must not run inside a transaction. A nil Tokens never
// renews.
type Tokens interface {
	Fresh(ctx context.Context, connection uuid.UUID, config, credentials map[string]string) (map[string]string, error)
}

// fresh is t.Fresh, or the credentials as they are when t is nil or the connection is
// not stored yet.
func fresh(ctx context.Context, t Tokens, connection uuid.UUID, config, credentials map[string]string) (map[string]string, error) {
	if t == nil || connection == uuid.Nil {
		return credentials, nil
	}
	return t.Fresh(ctx, connection, config, credentials)
}

// OAuthServers are the IMAP and SMTP servers of an OAuth provider (no username: the
// mailbox's own).
type OAuthServers struct {
	IMAP, SMTP Server
}

var (
	_ integrations.Provider      = Provider{}
	_ integrations.Capable       = Provider{}
	_ integrations.HealthChecker = Provider{}
	_ integrations.Describer     = Provider{}
)

// Key implements integrations.Provider.
func (Provider) Key() string { return Key }

// Capabilities implements integrations.Capable: no reply window, no templates, no webhook.
func (Provider) Capabilities() integrations.Capabilities {
	return integrations.Capabilities{
		FileFits:         func(_ string, size int64) bool { return size > 0 && size <= MaxFileBytes },
		MaxDownloadBytes: MaxMessageBytes,
		Email:            true,
		Quote:            true,
	}
}

// Fields implements integrations.Provider.
func (Provider) Fields() []integrations.Field {
	c := func(k string, req bool) integrations.Field {
		return integrations.Field{Key: k, Kind: integrations.KindConfig, Required: req}
	}
	return []integrations.Field{
		c(FieldAddress, true),
		// The servers are required for a password mailbox only: with OAuth they are the
		// provider's (Normalize and parse check them).
		c(FieldIMAPHost, false), c(FieldIMAPPort, false), c(FieldIMAPSecurity, false), c(FieldIMAPUsername, false),
		{Key: FieldIMAPPassword, Kind: integrations.KindSecret},
		c(FieldSMTPHost, false), c(FieldSMTPPort, false), c(FieldSMTPSecurity, false), c(FieldSMTPUsername, false),
		{Key: FieldSMTPPassword, Kind: integrations.KindSecret},
		c(FieldImportDays, false),
		// Spec 0044: written by the sign-in at Google or Microsoft, never typed.
		{Key: FieldAuth, Kind: integrations.KindConfig, Generated: true},
		{Key: FieldOAuthRefresh, Kind: integrations.KindSecret, Generated: true},
		{Key: FieldOAuthAccess, Kind: integrations.KindSecret, Generated: true},
		{Key: FieldOAuthExpiry, Kind: integrations.KindSecret, Generated: true},
	}
}

// Mailbox is a connection's settings, normalized.
type Mailbox struct {
	Address    string
	IMAP, SMTP Server
	ImportDays int
	// Auth is AuthPassword or an OAuth provider; with OAuth, Refresh is the refresh token
	// and Expiry when IMAP.Token (and SMTP.Token) expires.
	Auth    string
	Refresh string
	Expiry  time.Time
}

// Server is how to reach and log in to one mail server.
type Server struct {
	Host     string
	Port     int
	Security string
	Username string
	Password string
	// Token is the OAuth access token: when set, the login is SASL XOAUTH2 with Username
	// and Token instead of the password (spec 0044).
	Token string
}

// Addr is host:port.
func (s Server) Addr() string { return net.JoinHostPort(s.Host, strconv.Itoa(s.Port)) }

// Normalize implements integrations.Provider. The account is the mailbox address.
func (p Provider) Normalize(config, credentials map[string]string) (integrations.Account, error) {
	if auth := strings.TrimSpace(config[FieldAuth]); IsOAuth(auth) {
		srv, ok := p.OAuth[auth]
		if !ok {
			return integrations.Account{}, &integrations.ValidationError{Fields: []integrations.FieldError{{Field: "config." + FieldAuth, Code: "invalid"}}}
		}
		config = withServers(config, srv)
	}
	m, bad := parse(config, credentials)
	if len(bad) > 0 {
		return integrations.Account{}, &integrations.ValidationError{Fields: bad}
	}
	cfg := map[string]string{
		FieldAddress:  m.Address,
		FieldIMAPHost: m.IMAP.Host, FieldIMAPPort: strconv.Itoa(m.IMAP.Port), FieldIMAPSecurity: m.IMAP.Security, FieldIMAPUsername: m.IMAP.Username,
		FieldSMTPHost: m.SMTP.Host, FieldSMTPPort: strconv.Itoa(m.SMTP.Port), FieldSMTPSecurity: m.SMTP.Security, FieldSMTPUsername: m.SMTP.Username,
		FieldImportDays: strconv.Itoa(m.ImportDays),
	}
	if IsOAuth(m.Auth) {
		cfg[FieldAuth] = m.Auth
		creds := map[string]string{FieldOAuthRefresh: m.Refresh, FieldOAuthAccess: m.IMAP.Token,
			FieldOAuthExpiry: strconv.FormatInt(m.Expiry.Unix(), 10)}
		return integrations.Account{ExternalID: m.Address, Config: cfg, Credentials: creds}, nil
	}
	creds := map[string]string{FieldIMAPPassword: m.IMAP.Password}
	if pw := credentials[FieldSMTPPassword]; pw != "" {
		creds[FieldSMTPPassword] = pw
	}
	return integrations.Account{ExternalID: m.Address, Config: cfg, Credentials: creds}, nil
}

// withServers is config with the servers of an OAuth provider in place of its own.
func withServers(config map[string]string, srv OAuthServers) map[string]string {
	out := make(map[string]string, len(config)+6)
	for k, v := range config {
		out[k] = v
	}
	for prefix, s := range map[string]Server{"imap": srv.IMAP, "smtp": srv.SMTP} {
		out[prefix+"_host"], out[prefix+"_port"], out[prefix+"_security"] = s.Host, strconv.Itoa(s.Port), s.Security
	}
	return out
}

// FromAccount reads the settings of a normalized account (or of a connection's config and
// credentials). It never fails: values that do not parse were refused by Normalize.
func FromAccount(config, credentials map[string]string) Mailbox {
	m, _ := parse(config, credentials)
	return m
}

func parse(config, credentials map[string]string) (Mailbox, []integrations.FieldError) {
	var bad []integrations.FieldError
	fail := func(field, code string) { bad = append(bad, integrations.FieldError{Field: field, Code: code}) }
	var m Mailbox
	addr := strings.ToLower(strings.TrimSpace(config[FieldAddress]))
	if a, err := netmail.ParseAddress(addr); err != nil || a.Address != addr || len(addr) > MaxAddressLen || a.Name != "" {
		fail("config."+FieldAddress, "invalid")
	}
	m.Address = addr
	server := func(prefix string, defUser string) Server {
		s := Server{
			Host:     strings.ToLower(strings.TrimSpace(config[prefix+"_host"])),
			Security: strings.ToLower(strings.TrimSpace(config[prefix+"_security"])),
			Username: strings.TrimSpace(config[prefix+"_username"]),
		}
		empty := func(k string) bool {
			if strings.TrimSpace(config[prefix+k]) == "" {
				fail("config."+prefix+k, "required")
				return true
			}
			return false
		}
		if !empty("_host") && (len(s.Host) > MaxHostLen || (!hostname.MatchString(s.Host) && net.ParseIP(s.Host) == nil)) {
			fail("config."+prefix+"_host", "invalid")
		}
		p, err := strconv.Atoi(strings.TrimSpace(config[prefix+"_port"]))
		if !empty("_port") && (err != nil || p < 1 || p > 65535) {
			fail("config."+prefix+"_port", "invalid")
		}
		s.Port = p
		switch s.Security {
		case SecurityTLS, SecurityStartTLS, SecurityNone:
		default:
			if !empty("_security") {
				fail("config."+prefix+"_security", "invalid")
			}
		}
		if s.Username == "" {
			s.Username = defUser
		}
		if len(s.Username) > MaxUsernameLen || strings.ContainsAny(s.Username, "\r\n") {
			fail("config."+prefix+"_username", "invalid")
		}
		return s
	}
	m.IMAP = server("imap", addr)
	m.SMTP = server("smtp", m.IMAP.Username)
	switch m.Auth = strings.TrimSpace(config[FieldAuth]); m.Auth {
	case "", AuthPassword:
		m.Auth = AuthPassword
		m.IMAP.Password = credentials[FieldIMAPPassword]
		m.SMTP.Password = credentials[FieldSMTPPassword]
		if m.SMTP.Password == "" {
			m.SMTP.Password = m.IMAP.Password
		}
		if m.IMAP.Password == "" {
			fail("credentials."+FieldIMAPPassword, "required")
		}
		if strings.ContainsAny(m.IMAP.Password, "\r\n") || strings.ContainsAny(m.SMTP.Password, "\r\n") {
			fail("credentials."+FieldIMAPPassword, "invalid")
		}
	case AuthGoogle, AuthMicrosoft:
		m.Refresh, m.IMAP.Token = credentials[FieldOAuthRefresh], credentials[FieldOAuthAccess]
		m.SMTP.Token = m.IMAP.Token
		if m.Refresh == "" || strings.ContainsAny(m.Refresh+m.IMAP.Token, "\r\n\x01") {
			fail("credentials."+FieldOAuthRefresh, "invalid")
		}
		if sec, err := strconv.ParseInt(credentials[FieldOAuthExpiry], 10, 64); err == nil {
			m.Expiry = time.Unix(sec, 0)
		}
	default:
		fail("config."+FieldAuth, "invalid")
	}
	switch d := strings.TrimSpace(config[FieldImportDays]); d {
	case "", "0":
	case strconv.Itoa(MaxImportDays):
		m.ImportDays = MaxImportDays
	default:
		fail("config."+FieldImportDays, "invalid")
	}
	return m, bad
}

// Verify implements integrations.Provider: it logs in to IMAP (and opens INBOX) and to
// SMTP, and sends nothing.
func (p Provider) Verify(ctx context.Context, a integrations.Account) error {
	_, err := p.verify(ctx, a)
	return err
}

// Config keys Describe adds: where INBOX stood when the mailbox was connected, so the first
// reading starts there and no mail that arrives before it is lost (spec 0035 §4).
const (
	ConfigStartUIDValidity = "start_uid_validity"
	ConfigStartUID         = "start_uid"
)

// Describe implements integrations.Describer: Verify, plus where INBOX stands now.
func (p Provider) Describe(ctx context.Context, a integrations.Account) (map[string]string, error) {
	st, err := p.verify(ctx, a)
	if err != nil {
		return nil, err
	}
	return map[string]string{
		ConfigStartUIDValidity: strconv.FormatUint(uint64(st.UIDValidity), 10),
		ConfigStartUID:         strconv.FormatUint(uint64(st.UIDNext), 10),
	}, nil
}

func (p Provider) verify(ctx context.Context, a integrations.Account) (InboxState, error) {
	m := FromAccount(a.Config, a.Credentials)
	if err := p.Net.checkSecurity(m); err != nil {
		return InboxState{}, err
	}
	r, err := p.Net.OpenIMAP(ctx, m.IMAP)
	if err != nil {
		return InboxState{}, verifyError(err, RejectIMAPLogin, RejectIMAPUnreachable)
	}
	st, err := r.Inbox()
	r.Close()
	if err != nil {
		return InboxState{}, verifyError(err, RejectIMAPLogin, RejectIMAPUnreachable)
	}
	if err := p.Net.CheckSMTP(ctx, m.SMTP); err != nil {
		return InboxState{}, verifyError(err, RejectSMTPLogin, RejectSMTPUnreachable)
	}
	return st, nil
}

// CheckHealth implements integrations.HealthChecker with the same logins as Verify.
func (p Provider) CheckHealth(ctx context.Context, a integrations.Account, _ string) (integrations.HealthReport, error) {
	creds, err := fresh(ctx, p.Tokens, a.ConnectionID, a.Config, a.Credentials)
	if errors.Is(err, ErrLoginFailed) {
		return integrations.HealthReport{}, &integrations.RejectedError{Code: RejectIMAPLogin}
	}
	if err != nil {
		return integrations.HealthReport{}, fmt.Errorf("email: %w", integrations.ErrUnavailable)
	}
	a.Credentials = creds
	if err := p.Verify(ctx, a); err != nil {
		var rej *integrations.RejectedError
		if errors.As(err, &rej) && (rej.Code == RejectIMAPUnreachable || rej.Code == RejectSMTPUnreachable) {
			return integrations.HealthReport{}, fmt.Errorf("email: %w", integrations.ErrUnavailable)
		}
		return integrations.HealthReport{}, err
	}
	return integrations.HealthReport{}, nil
}

// verifyError turns a network or login failure into a coded rejection. A server that
// cannot be reached is a rejection too: the person typed its address and must fix it.
func verifyError(err error, login, unreachable string) error {
	switch {
	case errors.Is(err, ErrPrivateNetwork):
		return &integrations.RejectedError{Code: RejectPrivateNetwork}
	case errors.Is(err, ErrLoginFailed):
		return &integrations.RejectedError{Code: login}
	default:
		return &integrations.RejectedError{Code: unreachable}
	}
}
