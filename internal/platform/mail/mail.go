// Package mail sends transactional email (spec 0003): a Message, the Sender port and an
// SMTP implementation. It never logs recipients nor bodies: callers log only the kind of
// email and the result.
package mail

import (
	"context"
	"errors"
	"fmt"
	netmail "net/mail"
	"strings"
)

// ErrInvalidMessage is returned for a message that cannot be sent as is.
var ErrInvalidMessage = errors.New("mail: invalid message")

// Message is one email to one recipient, with a plain text body and an optional HTML
// alternative.
type Message struct {
	To      string
	Subject string
	Text    string
	HTML    string
}

// Validate checks there is exactly one valid recipient, a one-line subject and a body.
func (m Message) Validate() error {
	addr, err := netmail.ParseAddress(m.To)
	switch {
	case err != nil, addr.Address != strings.TrimSpace(m.To):
		return fmt.Errorf("%w: recipient", ErrInvalidMessage)
	case m.Subject == "" || strings.ContainsAny(m.Subject, "\r\n"):
		return fmt.Errorf("%w: subject", ErrInvalidMessage)
	case m.Text == "":
		return fmt.Errorf("%w: text body", ErrInvalidMessage)
	}
	return nil
}

// Sender sends one message. An error means it was not accepted by the server and the
// caller may retry.
type Sender interface {
	Send(ctx context.Context, m Message) error
}
