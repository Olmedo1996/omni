// Package mailtest has an in-memory mail.Sender for unit tests.
package mailtest

import (
	"context"
	"errors"
	"sync"

	"github.com/Olmedo1996/omni/internal/platform/mail"
)

// ErrFailed is returned by Send while FailNext is pending.
var ErrFailed = errors.New("mailtest: send failed")

// Sender records the messages sent. Safe for concurrent use.
type Sender struct {
	mu   sync.Mutex
	sent []mail.Message
	fail int
}

// NewSender returns an empty sender.
func NewSender() *Sender { return &Sender{} }

// Send records m, or fails if FailNext asked for it.
func (s *Sender) Send(_ context.Context, m mail.Message) error {
	if err := m.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail > 0 {
		s.fail--
		return ErrFailed
	}
	s.sent = append(s.sent, m)
	return nil
}

// FailNext makes the next n sends fail.
func (s *Sender) FailNext(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail = n
}

// Sent returns a copy of the messages sent so far.
func (s *Sender) Sent() []mail.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]mail.Message(nil), s.sent...)
}
