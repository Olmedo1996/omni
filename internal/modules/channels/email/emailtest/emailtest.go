// Package emailtest is a fake mail provider for tests and local trials (spec 0035 §11): an
// in-memory IMAP server with one mailbox and an SMTP server that keeps what omni sends. Both
// speak the real protocols without TLS, so omni must run with EMAIL_ALLOW_PRIVATE_NETWORK.
package emailtest

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"github.com/Olmedo1996/omni/internal/modules/channels/email"
)

// Sent is a mail the SMTP server accepted.
type Sent struct {
	From string
	To   []string
	Raw  []byte
	At   time.Time
}

// Server is the fake provider.
type Server struct {
	Username string
	IMAPAddr string
	SMTPAddr string

	mu        sync.Mutex
	password  string
	tokens    map[string]bool // OAuth access tokens accepted with XOAUTH2 (spec 0044)
	sent      []Sent
	failSends int
	rejectAll bool
	inbox     *imapmemserver.User
	imap      *imapserver.Server
	smtp      *smtp.Server
	lnIMAP    net.Listener
	lnSMTP    net.Listener
}

// Start listens on imapAddr and smtpAddr ("127.0.0.1:0" picks free ports) with one
// account.
func Start(imapAddr, smtpAddr, username, password string) (*Server, error) {
	s := &Server{Username: username, password: password}
	mem := imapmemserver.New()
	s.inbox = imapmemserver.NewUser(username, internalPassword)
	if err := s.inbox.Create("INBOX", nil); err != nil {
		return nil, err
	}
	mem.AddUser(s.inbox)
	s.imap = imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return &imapSession{Session: mem.NewSession(), s: s}, nil, nil
		},
		Caps:         imap.CapSet{imap.CapIMAP4rev1: {}},
		InsecureAuth: true,
		Logger:       log.New(io.Discard, "", 0),
	})
	var err error
	var lc net.ListenConfig
	if s.lnIMAP, err = lc.Listen(context.Background(), "tcp", imapAddr); err != nil {
		return nil, err
	}
	s.IMAPAddr = s.lnIMAP.Addr().String()
	go func() { _ = s.imap.Serve(s.lnIMAP) }()

	s.smtp = smtp.NewServer(smtp.BackendFunc(func(*smtp.Conn) (smtp.Session, error) { return &smtpSession{s: s}, nil }))
	s.smtp.Domain = "fake.mail.test"
	s.smtp.AllowInsecureAuth = true
	s.smtp.ReadTimeout = 30 * time.Second
	s.smtp.WriteTimeout = 30 * time.Second
	s.smtp.ErrorLog = log.New(io.Discard, "", 0)
	if s.lnSMTP, err = lc.Listen(context.Background(), "tcp", smtpAddr); err != nil {
		_ = s.lnIMAP.Close()
		return nil, err
	}
	s.SMTPAddr = s.lnSMTP.Addr().String()
	go func() { _ = s.smtp.Serve(s.lnSMTP) }()
	return s, nil
}

// Close stops both servers.
func (s *Server) Close() {
	_ = s.imap.Close()
	_ = s.smtp.Close()
}

// SetPassword changes the account's password (a person changed it at the provider).
func (s *Server) SetPassword(p string) {
	s.mu.Lock()
	s.password = p
	s.mu.Unlock()
}

// AcceptToken makes token a valid OAuth access token for XOAUTH2 logins.
func (s *Server) AcceptToken(token string) {
	s.mu.Lock()
	if s.tokens == nil {
		s.tokens = map[string]bool{}
	}
	s.tokens[token] = true
	s.mu.Unlock()
}

// RefuseTokens forgets every access token: XOAUTH2 logins fail until new ones are accepted.
func (s *Server) RefuseTokens() {
	s.mu.Lock()
	s.tokens = nil
	s.mu.Unlock()
}

func (s *Server) checkToken(user, token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.EqualFold(user, s.Username) && s.tokens[token]
}

// xoauth2Server checks an XOAUTH2 initial response with check.
type xoauth2Server struct {
	check  func(user, token string) error
	failed bool
}

func (x *xoauth2Server) Next(resp []byte) ([]byte, bool, error) {
	if x.failed {
		// The client answered the error challenge: now the login fails.
		return nil, true, errors.New("invalid token")
	}
	if resp == nil {
		return []byte{}, false, nil
	}
	user, token, err := email.ParseXOAuth2(resp)
	if err == nil {
		err = x.check(user, token)
	}
	if err != nil {
		x.failed = true
		return []byte(`{"status":"401","schemes":"Bearer","scope":"https://mail.google.com/"}`), false, nil
	}
	return nil, true, nil
}

func (s *Server) checkPassword(user, pass string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return user == s.Username && pass == s.password
}

// FailSends makes the next n sends fail with a temporary error (451).
func (s *Server) FailSends(n int) {
	s.mu.Lock()
	s.failSends = n
	s.mu.Unlock()
}

// RejectSends makes every send fail with a permanent error (550) while on.
func (s *Server) RejectSends(on bool) {
	s.mu.Lock()
	s.rejectAll = on
	s.mu.Unlock()
}

// Sent returns the mail omni sent, oldest first.
func (s *Server) Sent() []Sent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Sent(nil), s.sent...)
}

// Deliver puts a raw message in INBOX, as if it had just arrived. It returns its UID.
func (s *Server) Deliver(raw []byte) (uint32, error) {
	d, err := s.inbox.Append("INBOX", literal{bytes.NewReader(raw), int64(len(raw))}, &imap.AppendOptions{Time: time.Now()})
	if err != nil {
		return 0, err
	}
	return uint32(d.UID), nil
}

type literal struct {
	*bytes.Reader
	size int64
}

func (l literal) Size() int64 { return l.size }

type imapSession struct {
	imapserver.Session
	s *Server
}

func (sess *imapSession) Login(username, password string) error {
	if !sess.s.checkPassword(username, password) {
		return imapserver.ErrAuthFailed
	}
	// The memory server checks the password it was created with.
	return sess.Session.Login(username, internalPassword)
}

// AuthenticateMechanisms implements imapserver.SessionSASL.
func (sess *imapSession) AuthenticateMechanisms() []string {
	return []string{sasl.Plain, email.XOAuth2}
}

// Authenticate implements imapserver.SessionSASL.
func (sess *imapSession) Authenticate(mech string) (sasl.Server, error) {
	switch mech {
	case sasl.Plain:
		return sasl.NewPlainServer(func(_, username, password string) error { return sess.Login(username, password) }), nil
	case email.XOAuth2:
		return &xoauth2Server{check: func(user, token string) error {
			if !sess.s.checkToken(user, token) {
				return imapserver.ErrAuthFailed
			}
			return sess.Session.Login(sess.s.Username, internalPassword)
		}}, nil
	}
	return nil, &imap.Error{Type: imap.StatusResponseTypeNo, Text: "SASL mechanism not supported"}
}

// internalPassword is the memory server's own password: the fake checks the account's
// (changeable) password first and then logs the memory session in with this one.
const internalPassword = "fake-internal"

type smtpSession struct {
	s      *Server
	authed bool
	from   string
	to     []string
}

func (ss *smtpSession) AuthMechanisms() []string { return []string{sasl.Plain, email.XOAuth2} }

func (ss *smtpSession) Auth(mech string) (sasl.Server, error) {
	if mech == email.XOAuth2 {
		return &xoauth2Server{check: func(user, token string) error {
			if !ss.s.checkToken(user, token) {
				return errors.New("invalid token")
			}
			ss.authed = true
			return nil
		}}, nil
	}
	return sasl.NewPlainServer(func(_, username, password string) error {
		if !ss.s.checkPassword(username, password) {
			return errors.New("invalid credentials")
		}
		ss.authed = true
		return nil
	}), nil
}

func (ss *smtpSession) Mail(from string, _ *smtp.MailOptions) error {
	if !ss.authed {
		return smtp.ErrAuthRequired
	}
	ss.from = from
	return nil
}

func (ss *smtpSession) Rcpt(to string, _ *smtp.RcptOptions) error {
	ss.to = append(ss.to, to)
	return nil
}

func (ss *smtpSession) Data(r io.Reader) error {
	raw, err := io.ReadAll(io.LimitReader(r, 50<<20))
	if err != nil {
		return err
	}
	s := ss.s
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.rejectAll:
		return &smtp.SMTPError{Code: 550, EnhancedCode: smtp.EnhancedCode{5, 1, 1}, Message: "mailbox unavailable"}
	case s.failSends > 0:
		s.failSends--
		return &smtp.SMTPError{Code: 451, EnhancedCode: smtp.EnhancedCode{4, 3, 0}, Message: "try again later"}
	}
	s.sent = append(s.sent, Sent{From: ss.from, To: append([]string(nil), ss.to...), Raw: raw, At: time.Now()})
	return nil
}

func (ss *smtpSession) Reset()        { ss.from, ss.to = "", nil }
func (ss *smtpSession) Logout() error { return nil }

// Mail is a message a customer writes.
type Mail struct {
	From, FromName string
	To             string
	Cc             []string
	Subject        string
	Text           string
	HTML           string
	MessageID      string // without angle brackets; generated when empty
	InReplyTo      string
	References     []string
	Headers        map[string]string
	Files          []File
	Date           time.Time
}

// File is an attachment of a Mail.
type File struct {
	Name, Type string
	Body       []byte
	Inline     bool
	ContentID  string
}

// Raw builds the RFC 5322 message of m.
func (m Mail) Raw() []byte {
	var b bytes.Buffer
	date := m.Date
	if date.IsZero() {
		date = time.Now()
	}
	id := m.MessageID
	if id == "" {
		id = fmt.Sprintf("%d.fake@%s", date.UnixNano(), domainOf(m.From))
	}
	w := func(k, v string) { fmt.Fprintf(&b, "%s: %s\r\n", k, v) }
	if m.FromName != "" {
		w("From", mime.QEncoding.Encode("utf-8", m.FromName)+" <"+m.From+">")
	} else {
		w("From", m.From)
	}
	w("To", m.To)
	if len(m.Cc) > 0 {
		w("Cc", strings.Join(m.Cc, ", "))
	}
	w("Subject", mime.QEncoding.Encode("utf-8", m.Subject))
	w("Date", date.Format(time.RFC1123Z))
	w("Message-ID", "<"+id+">")
	if m.InReplyTo != "" {
		w("In-Reply-To", "<"+m.InReplyTo+">")
	}
	if len(m.References) > 0 {
		refs := make([]string, len(m.References))
		for i, r := range m.References {
			refs[i] = "<" + r + ">"
		}
		w("References", strings.Join(refs, " "))
	}
	for k, v := range m.Headers {
		w(k, v)
	}
	w("MIME-Version", "1.0")
	const outer, alt = "omni-fake-mixed", "omni-fake-alt"
	w("Content-Type", `multipart/mixed; boundary="`+outer+`"`)
	b.WriteString("\r\n")
	fmt.Fprintf(&b, "--%s\r\nContent-Type: multipart/alternative; boundary=\"%s\"\r\n\r\n", outer, alt)
	fmt.Fprintf(&b, "--%s\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n%s\r\n", alt, m.Text)
	if m.HTML != "" {
		fmt.Fprintf(&b, "--%s\r\nContent-Type: text/html; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n%s\r\n", alt, m.HTML)
	}
	fmt.Fprintf(&b, "--%s--\r\n", alt)
	for _, f := range m.Files {
		disp := "attachment"
		if f.Inline {
			disp = "inline"
		}
		fmt.Fprintf(&b, "--%s\r\nContent-Type: %s; name=\"%s\"\r\nContent-Disposition: %s; filename=\"%s\"\r\nContent-Transfer-Encoding: base64\r\n", outer, f.Type, f.Name, disp, f.Name)
		if f.ContentID != "" {
			fmt.Fprintf(&b, "Content-ID: <%s>\r\n", f.ContentID)
		}
		b.WriteString("\r\n")
		b.WriteString(base64Lines(f.Body))
	}
	fmt.Fprintf(&b, "--%s--\r\n", outer)
	return b.Bytes()
}

func base64Lines(b []byte) string {
	enc := base64.StdEncoding.EncodeToString(b)
	var sb strings.Builder
	for len(enc) > 76 {
		sb.WriteString(enc[:76])
		sb.WriteString("\r\n")
		enc = enc[76:]
	}
	sb.WriteString(enc)
	sb.WriteString("\r\n")
	return sb.String()
}

func domainOf(addr string) string {
	if _, d, ok := strings.Cut(addr, "@"); ok {
		return d
	}
	return "fake.mail.test"
}
