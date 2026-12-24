package email

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/textproto"
	"strings"
	"syscall"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	gomail "github.com/wneessen/go-mail"

	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

// Errors of the network side. They never carry an address, a username or a password.
var (
	// ErrPrivateNetwork: the server resolves to a private, loopback or link-local address
	// and EMAIL_ALLOW_PRIVATE_NETWORK is off (spec 0035 §5).
	ErrPrivateNetwork = errors.New("email: the server is in a private network")
	// ErrLoginFailed: the server refused the username or the password.
	ErrLoginFailed = errors.New("email: login refused")
)

// Network is how the channel reaches mail servers. The zero value refuses private networks
// and uses DefaultTimeout.
type Network struct {
	// AllowPrivate lets servers live in a private network and connect without TLS
	// (development and tests only).
	AllowPrivate bool
	// Timeout bounds a whole session with a server; 0 means DefaultTimeout.
	Timeout time.Duration
	// TLSConfig overrides the TLS settings (tests with a self-signed server); nil is the
	// system's roots with the server name checked.
	TLSConfig *tls.Config
}

func (n Network) timeout() time.Duration {
	if n.Timeout > 0 {
		return n.Timeout
	}
	return DefaultTimeout
}

// checkSecurity refuses a connection without TLS outside development.
func (n Network) checkSecurity(m Mailbox) error {
	if !n.AllowPrivate && (m.IMAP.Security == SecurityNone || m.SMTP.Security == SecurityNone) {
		return &integrations.RejectedError{Code: RejectInsecure}
	}
	return nil
}

// dial opens a TCP connection, refusing private addresses at connect time (after DNS, so
// a name that resolves to an internal address is caught too).
func (n Network) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	d := net.Dialer{Timeout: n.timeout()}
	if !n.AllowPrivate {
		d.Control = func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			if ip := net.ParseIP(host); ip == nil || isPrivate(ip) {
				return ErrPrivateNetwork
			}
			return nil
		}
	}
	conn, err := d.DialContext(ctx, network, addr)
	if errors.Is(err, ErrPrivateNetwork) {
		return nil, ErrPrivateNetwork
	}
	return conn, err
}

func isPrivate(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast()
}

func (n Network) tlsConfig(host string) *tls.Config {
	if n.TLSConfig != nil {
		c := n.TLSConfig.Clone()
		if c.ServerName == "" {
			c.ServerName = host
		}
		return c
	}
	return &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
}

// Reader is an open IMAP session.
type Reader struct {
	c    *imapclient.Client
	conn net.Conn
	stop func() bool
}

// OpenIMAP connects and logs in. The session ends when ctx ends or after the timeout.
func (n Network) OpenIMAP(ctx context.Context, s Server) (*Reader, error) {
	if s.Security == SecurityNone && !n.AllowPrivate {
		return nil, &integrations.RejectedError{Code: RejectInsecure}
	}
	conn, err := n.dial(ctx, "tcp", s.Addr())
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(4 * n.timeout()))
	opts := &imapclient.Options{TLSConfig: n.tlsConfig(s.Host)}
	var c *imapclient.Client
	switch s.Security {
	case SecurityTLS:
		tc := tls.Client(conn, opts.TLSConfig)
		if err := tc.HandshakeContext(ctx); err != nil {
			_ = conn.Close()
			return nil, fmt.Errorf("email: imap tls: %w", err)
		}
		conn = tc
		c = imapclient.New(conn, opts)
	case SecurityStartTLS:
		c, err = imapclient.NewStartTLS(conn, opts)
		if err != nil {
			_ = conn.Close()
			return nil, fmt.Errorf("email: imap starttls: %w", err)
		}
	default:
		c = imapclient.New(conn, opts)
	}
	r := &Reader{c: c, conn: conn}
	r.stop = context.AfterFunc(ctx, func() { _ = conn.Close() })
	if err := c.WaitGreeting(); err != nil {
		r.Close()
		return nil, fmt.Errorf("email: imap greeting: %w", err)
	}
	login := func() error { return c.Login(s.Username, s.Password).Wait() }
	if s.Token != "" {
		login = func() error { return c.Authenticate(XOAuth2Client(s.Username, s.Token)) }
	}
	if err := login(); err != nil {
		r.Close()
		var ie *imap.Error
		if errors.As(err, &ie) {
			return nil, ErrLoginFailed
		}
		return nil, fmt.Errorf("email: imap login: %w", err)
	}
	return r, nil
}

// Close logs out and closes the connection.
func (r *Reader) Close() {
	if r.stop != nil {
		r.stop()
	}
	_ = r.c.Logout().Wait()
	_ = r.c.Close()
}

// InboxState is what SELECT says of INBOX.
type InboxState struct {
	UIDValidity uint32
	UIDNext     uint32
	Messages    uint32
}

// Inbox selects INBOX read-only (nothing is marked read or moved).
func (r *Reader) Inbox() (InboxState, error) {
	d, err := r.c.Select("INBOX", &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return InboxState{}, fmt.Errorf("email: select inbox: %w", err)
	}
	return InboxState{UIDValidity: d.UIDValidity, UIDNext: uint32(d.UIDNext), Messages: d.NumMessages}, nil
}

// UIDsFrom returns the UIDs of INBOX at or after from, in order, at most limit.
func (r *Reader) UIDsFrom(from uint32, limit int) ([]uint32, error) {
	var set imap.UIDSet
	set.AddRange(imap.UID(from), 0) // from:*
	d, err := r.c.UIDSearch(&imap.SearchCriteria{UID: []imap.UIDSet{set}}, nil).Wait()
	if err != nil {
		return nil, fmt.Errorf("email: search: %w", err)
	}
	var out []uint32
	for _, u := range d.AllUIDs() {
		// "n:*" also matches the last message when every UID is below n (RFC 3501 §6.4.8).
		if uint32(u) >= from {
			out = append(out, uint32(u))
		}
	}
	sortUIDs(out)
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// UIDsSince returns the UIDs of INBOX that arrived on or after the day of t.
func (r *Reader) UIDsSince(t time.Time) ([]uint32, error) {
	d, err := r.c.UIDSearch(&imap.SearchCriteria{Since: t}, nil).Wait()
	if err != nil {
		return nil, fmt.Errorf("email: search: %w", err)
	}
	out := make([]uint32, 0, len(d.AllUIDs()))
	for _, u := range d.AllUIDs() {
		out = append(out, uint32(u))
	}
	sortUIDs(out)
	return out, nil
}

// Fetched is one raw message.
type Fetched struct {
	UID  uint32
	Size int64
	Raw  []byte // nil when the message is over MaxMessageBytes
}

// Fetch downloads the messages with BODY.PEEK[] (it does not set \Seen). A message over
// MaxMessageBytes comes back without Raw.
func (r *Reader) Fetch(uids []uint32) ([]Fetched, error) {
	if len(uids) == 0 {
		return nil, nil
	}
	sizes, err := r.c.Fetch(uidSet(uids), &imap.FetchOptions{UID: true, RFC822Size: true}).Collect()
	if err != nil {
		return nil, fmt.Errorf("email: fetch sizes: %w", err)
	}
	var small []uint32
	out := make(map[uint32]*Fetched, len(sizes))
	for _, m := range sizes {
		f := &Fetched{UID: uint32(m.UID), Size: m.RFC822Size}
		out[f.UID] = f
		if m.RFC822Size <= MaxMessageBytes {
			small = append(small, f.UID)
		}
	}
	if len(small) > 0 {
		section := &imap.FetchItemBodySection{Peek: true}
		bodies, err := r.c.Fetch(uidSet(small), &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{section}}).Collect()
		if err != nil {
			return nil, fmt.Errorf("email: fetch bodies: %w", err)
		}
		for _, m := range bodies {
			if f, ok := out[uint32(m.UID)]; ok {
				f.Raw = m.FindBodySection(section)
			}
		}
	}
	list := make([]Fetched, 0, len(out))
	for _, u := range uids {
		if f, ok := out[u]; ok {
			list = append(list, *f)
		}
	}
	return list, nil
}

func uidSet(uids []uint32) imap.UIDSet {
	var s imap.UIDSet
	for _, u := range uids {
		s.AddNum(imap.UID(u))
	}
	return s
}

func sortUIDs(u []uint32) {
	for i := 1; i < len(u); i++ {
		for j := i; j > 0 && u[j] < u[j-1]; j-- {
			u[j], u[j-1] = u[j-1], u[j]
		}
	}
}

// smtpClient builds a go-mail client for s with the guarded dialer.
func (n Network) smtpClient(s Server) (*gomail.Client, error) {
	opts := []gomail.Option{
		gomail.WithPort(s.Port), gomail.WithTimeout(n.timeout()),
		gomail.WithDialContextFunc(n.dial), gomail.WithTLSConfig(n.tlsConfig(s.Host)),
	}
	switch s.Security {
	case SecurityTLS:
		opts = append(opts, gomail.WithSSL())
	case SecurityStartTLS:
		opts = append(opts, gomail.WithTLSPolicy(gomail.TLSMandatory))
	default:
		if !n.AllowPrivate {
			return nil, &integrations.RejectedError{Code: RejectInsecure}
		}
		opts = append(opts, gomail.WithTLSPolicy(gomail.NoTLS))
	}
	if s.Token != "" {
		opts = append(opts, gomail.WithSMTPAuth(gomail.SMTPAuthXOAUTH2), gomail.WithUsername(s.Username), gomail.WithPassword(s.Token))
	} else if s.Username != "" && s.Password != "" {
		auth := gomail.SMTPAuthAutoDiscover
		if s.Security == SecurityNone {
			auth = gomail.SMTPAuthPlainNoEnc // development servers without TLS only (AllowPrivate)
		}
		opts = append(opts, gomail.WithSMTPAuth(auth), gomail.WithUsername(s.Username), gomail.WithPassword(s.Password))
	}
	return gomail.NewClient(s.Host, opts...)
}

// CheckSMTP connects, negotiates TLS and logs in, and sends nothing.
func (n Network) CheckSMTP(ctx context.Context, s Server) error {
	c, err := n.smtpClient(s)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, n.timeout())
	defer cancel()
	if err := c.DialWithContext(ctx); err != nil {
		return smtpError(err)
	}
	return c.Close()
}

// SendError is a failed send. Permanent says retrying cannot help (5xx after the server
// read the message or its recipients). Code is the SMTP code, never the server's text.
type SendError struct {
	Permanent bool
	Code      int
	err       error
}

func (e *SendError) Error() string {
	return fmt.Sprintf("email: send failed (smtp %d, permanent %t)", e.Code, e.Permanent)
}

func (e *SendError) Unwrap() error { return e.err }

func smtpError(err error) error {
	if errors.Is(err, ErrPrivateNetwork) {
		return ErrPrivateNetwork
	}
	var tp *textproto.Error
	if errors.As(err, &tp) && (tp.Code == 534 || tp.Code == 535 || tp.Code == 530) {
		return ErrLoginFailed
	}
	if strings.Contains(err.Error(), "SMTP AUTH failed") {
		return ErrLoginFailed
	}
	var se *gomail.SendError
	if errors.As(err, &se) {
		return &SendError{Permanent: !se.IsTemp() && se.ErrorCode() >= 500, Code: se.ErrorCode(), err: fmt.Errorf("smtp step %s", se.Reason)}
	}
	return fmt.Errorf("email: smtp: %w", err)
}
