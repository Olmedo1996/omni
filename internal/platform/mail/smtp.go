package mail

import (
	"context"
	"errors"
	"fmt"
	netmail "net/mail"

	gomail "github.com/wneessen/go-mail"

	"github.com/Olmedo1996/omni/internal/platform/config"
)

// SMTPSender sends through an SMTP server with go-mail (STARTTLS/TLS, MIME, multipart).
// One connection per message: transactional email volume is low and it keeps the sender
// stateless.
type SMTPSender struct {
	cfg  config.SMTP
	from string
}

// NewSMTPSender validates the configuration. It does not connect.
func NewSMTPSender(cfg config.SMTP) (*SMTPSender, error) {
	if _, err := netmail.ParseAddress(cfg.From); err != nil {
		return nil, fmt.Errorf("mail: SMTP_FROM is not a valid address")
	}
	if _, err := clientOptions(cfg); err != nil {
		return nil, err
	}
	return &SMTPSender{cfg: cfg, from: cfg.From}, nil
}

func clientOptions(cfg config.SMTP) ([]gomail.Option, error) {
	opts := []gomail.Option{gomail.WithPort(cfg.Port), gomail.WithTimeout(cfg.Timeout)}
	switch cfg.TLS {
	case config.SMTPNone:
		opts = append(opts, gomail.WithTLSPolicy(gomail.NoTLS))
	case config.SMTPStartTLS:
		opts = append(opts, gomail.WithTLSPolicy(gomail.TLSMandatory))
	case config.SMTPTLS:
		opts = append(opts, gomail.WithSSL())
	default:
		return nil, fmt.Errorf("mail: unknown SMTP_TLS %q", cfg.TLS)
	}
	if cfg.Username != "" {
		opts = append(opts, gomail.WithSMTPAuth(gomail.SMTPAuthAutoDiscover),
			gomail.WithUsername(cfg.Username), gomail.WithPassword(cfg.Password))
	}
	return opts, nil
}

// Send sends m within the configured timeout. Errors never include the recipient or
// the body.
func (s *SMTPSender) Send(ctx context.Context, m Message) error {
	if err := m.Validate(); err != nil {
		return err
	}
	msg := gomail.NewMsg()
	if err := msg.From(s.from); err != nil {
		return fmt.Errorf("mail: from: %w", ErrInvalidMessage)
	}
	if err := msg.To(m.To); err != nil {
		return fmt.Errorf("mail: to: %w", ErrInvalidMessage)
	}
	msg.Subject(m.Subject)
	msg.SetMessageID()
	msg.SetDate()
	msg.SetBodyString(gomail.TypeTextPlain, m.Text)
	if m.HTML != "" {
		msg.AddAlternativeString(gomail.TypeTextHTML, m.HTML)
	}

	opts, err := clientOptions(s.cfg)
	if err != nil {
		return err
	}
	c, err := gomail.NewClient(s.cfg.Host, opts...)
	if err != nil {
		return fmt.Errorf("mail: client: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, s.cfg.Timeout)
	defer cancel()
	if err := c.DialAndSendWithContext(ctx, msg); err != nil {
		return sendError(err)
	}
	return nil
}

// sendError keeps what helps to operate (the failing step and the SMTP code) and drops
// the rest: go-mail's SendError lists the affected recipients in Error(), and job
// errors are stored by River and logged.
func sendError(err error) error {
	var se *gomail.SendError
	if errors.As(err, &se) {
		return fmt.Errorf("mail: send failed: %s (smtp %d %s, temporary %t)", se.Reason, se.ErrorCode(), se.EnhancedStatusCode(), se.IsTemp())
	}
	// Dial, TLS and timeout errors name the server, never the recipient.
	return fmt.Errorf("mail: send: %w", err)
}

// Check connects to the server, negotiates TLS and authenticates, and quits without
// sending anything (omni config check --connect, spec 0025).
func (s *SMTPSender) Check(ctx context.Context) error {
	opts, err := clientOptions(s.cfg)
	if err != nil {
		return err
	}
	c, err := gomail.NewClient(s.cfg.Host, opts...)
	if err != nil {
		return fmt.Errorf("mail: client: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, s.cfg.Timeout)
	defer cancel()
	if err := c.DialWithContext(ctx); err != nil {
		return sendError(err)
	}
	return c.Close()
}
