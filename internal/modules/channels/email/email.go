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
)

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
	}
}

// Fields implements integrations.Provider.
func (Provider) Fields() []integrations.Field {
	c := func(k string, req bool) integrations.Field {
		return integrations.Field{Key: k, Kind: integrations.KindConfig, Required: req}
	}
	return []integrations.Field{
		c(FieldAddress, true),
		c(FieldIMAPHost, true), c(FieldIMAPPort, true), c(FieldIMAPSecurity, true), c(FieldIMAPUsername, false),
		{Key: FieldIMAPPassword, Kind: integrations.KindSecret, Required: true},
		c(FieldSMTPHost, true), c(FieldSMTPPort, true), c(FieldSMTPSecurity, true), c(FieldSMTPUsername, false),
		{Key: FieldSMTPPassword, Kind: integrations.KindSecret},
		c(FieldImportDays, false),
	}
}

// Mailbox is a connection's settings, normalized.
type Mailbox struct {
	Address    string
	IMAP, SMTP Server
	ImportDays int
}

// Server is how to reach and log in to one mail server.
type Server struct {
	Host     string
	Port     int
	Security string
	Username string
	Password string
}

// Addr is host:port.
func (s Server) Addr() string { return net.JoinHostPort(s.Host, strconv.Itoa(s.Port)) }

// Normalize implements integrations.Provider. The account is the mailbox address.
func (Provider) Normalize(config, credentials map[string]string) (integrations.Account, error) {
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
	creds := map[string]string{FieldIMAPPassword: m.IMAP.Password}
	if p := credentials[FieldSMTPPassword]; p != "" {
		creds[FieldSMTPPassword] = p
	}
	return integrations.Account{ExternalID: m.Address, Config: cfg, Credentials: creds}, nil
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
		if s.Host == "" || len(s.Host) > MaxHostLen || (!hostname.MatchString(s.Host) && net.ParseIP(s.Host) == nil) {
			fail("config."+prefix+"_host", "invalid")
		}
		p, err := strconv.Atoi(strings.TrimSpace(config[prefix+"_port"]))
		if err != nil || p < 1 || p > 65535 {
			fail("config."+prefix+"_port", "invalid")
		}
		s.Port = p
		switch s.Security {
		case SecurityTLS, SecurityStartTLS, SecurityNone:
		default:
			fail("config."+prefix+"_security", "invalid")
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
	m.IMAP.Password = credentials[FieldIMAPPassword]
	m.SMTP.Password = credentials[FieldSMTPPassword]
	if m.SMTP.Password == "" {
		m.SMTP.Password = m.IMAP.Password
	}
	if strings.ContainsAny(m.IMAP.Password, "\r\n") || strings.ContainsAny(m.SMTP.Password, "\r\n") {
		fail("credentials."+FieldIMAPPassword, "invalid")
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
