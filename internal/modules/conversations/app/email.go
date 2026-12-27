package app

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// ParentEmail is the contact's latest mail of a conversation: what a reply answers (spec
// 0035 §4).
type ParentEmail struct {
	Subject, FromAddress, FromName string
	Cc                             []string
	HeaderMessageID                string
	References                     []string
	Body                           string
	At                             time.Time
}

// EmailInput is what an agent sets on a reply in an email inbox. Nil fields take their
// default: the parent's CC, "Re: <parent subject>" and quoting the previous mail.
type EmailInput struct {
	Cc, Bcc       []string
	Subject       *string
	QuotePrevious *bool
	// ListUnsubscribe and UnsubscribePage are set by a campaign (spec 0059 PR 2), never by the API.
	ListUnsubscribe, UnsubscribePage string
}

// EmailDelivery is what the email channel needs to send a reply.
type EmailDelivery struct {
	Subject       string
	Cc, Bcc       []string
	QuotePrevious bool
	// Parent is the mail the reply answers; nil when the contact never wrote by mail.
	Parent *ParentEmail
	// AgentID is the person who wrote the reply (for the sender name), nil for a rule.
	AgentID *uuid.UUID
	// Sender is the From name and language of the reply; empty without EmailSenders.
	Sender EmailSender
	// ListUnsubscribe and UnsubscribePage are the unsubscribe addresses of a campaign mail.
	ListUnsubscribe, UnsubscribePage string
}

// EmailSender is the From name of an email reply and the language of its quote line.
type EmailSender struct{ Name, Locale string }

// EmailSenders is an optional side of Inboxes: the From name of a reply by the person
// (nil: an automation) in the inbox, from its sender-name style (spec 0022). In the
// transaction of ctx.
type EmailSenders interface {
	EmailSender(ctx context.Context, inbox uuid.UUID, agent *uuid.UUID) (EmailSender, error)
}

func (in *EmailInput) validate() error {
	if in == nil {
		return nil
	}
	if len(in.Cc) > domain.MaxEmailRecipients || len(in.Bcc) > domain.MaxEmailRecipients {
		return domain.ErrInvalidMessage
	}
	for _, list := range [][]string{in.Cc, in.Bcc} {
		for i, a := range list {
			a = strings.ToLower(strings.TrimSpace(a))
			if !domain.ValidEmailAddress(a) {
				return domain.ErrInvalidMessage
			}
			list[i] = a
		}
	}
	if in.Subject != nil {
		s := strings.TrimSpace(*in.Subject)
		if utf8.RuneCountInString(s) > domain.MaxEmailSubject || strings.ContainsAny(s, "\r\n") {
			return domain.ErrInvalidMessage
		}
		in.Subject = &s
	}
	return nil
}

var replyPrefix = regexp.MustCompile(`(?i)^\s*(re|aw|rv|sv)\s*:`)

// replySubject is "Re: subject" unless it already says so.
func replySubject(subject string) string {
	subject = strings.TrimSpace(subject)
	if subject == "" || replyPrefix.MatchString(subject) {
		return subject
	}
	return "Re: " + subject
}

// emailOf builds the mail side of a reply in the transaction of ctx.
func (s *Service) emailOf(ctx context.Context, conversation uuid.UUID, in *EmailInput, replyTo *uuid.UUID) (domain.MessageEmail, error) {
	parent, err := s.d.Messages.LastIncomingEmail(ctx, conversation)
	hasParent := err == nil
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return domain.MessageEmail{}, err
	}
	e := domain.MessageEmail{QuotePrevious: true}
	if hasParent {
		e.Subject = replySubject(parent.Subject)
		e.Cc = parent.Cc
		e.InReplyTo = parent.HeaderMessageID
	}
	if replyTo != nil {
		// A quoted mail is the one the reply answers (spec 0055): its client threads it there.
		byID, err := s.d.Messages.EmailsFor(ctx, []uuid.UUID{*replyTo})
		if err != nil {
			return domain.MessageEmail{}, err
		}
		if q, ok := byID[*replyTo]; ok && q.HeaderMessageID != "" {
			e.InReplyTo = q.HeaderMessageID
		}
	}
	if in != nil {
		if in.Subject != nil {
			e.Subject = *in.Subject
		}
		if in.Cc != nil {
			e.Cc = in.Cc
		}
		e.Bcc = in.Bcc
		e.ListUnsubscribe, e.UnsubscribePage = in.ListUnsubscribe, in.UnsubscribePage
		if in.QuotePrevious != nil {
			e.QuotePrevious = *in.QuotePrevious
		}
	}
	if !hasParent {
		e.QuotePrevious = false
	}
	return e, nil
}

// deliveryEmail is the mail side of a delivery, read in the transaction of ctx; nil when
// the message has none.
func (s *Service) deliveryEmail(ctx context.Context, inbox uuid.UUID, m domain.Message) (*EmailDelivery, error) {
	byID, err := s.d.Messages.EmailsFor(ctx, []uuid.UUID{m.ID})
	if err != nil {
		return nil, err
	}
	e, ok := byID[m.ID]
	if !ok {
		return nil, nil
	}
	d := &EmailDelivery{Subject: e.Subject, Cc: e.Cc, Bcc: e.Bcc, QuotePrevious: e.QuotePrevious,
		ListUnsubscribe: e.ListUnsubscribe, UnsubscribePage: e.UnsubscribePage}
	if m.SenderType == domain.ActorUser {
		d.AgentID = m.SenderID
	}
	parent, err := s.d.Messages.LastIncomingEmail(ctx, m.ConversationID)
	switch {
	case err == nil:
		d.Parent = &parent
	case !errors.Is(err, domain.ErrNotFound):
		return nil, err
	}
	if senders, ok := s.d.Inboxes.(EmailSenders); ok {
		if d.Sender, err = senders.EmailSender(ctx, inbox, d.AgentID); err != nil {
			return nil, err
		}
	}
	return d, nil
}

// withEmails fills the mail side (without HTML) of the messages that have one.
func (s *Service) withEmails(ctx context.Context, list []domain.Message) error {
	if len(list) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(list))
	for i, m := range list {
		ids[i] = m.ID
	}
	byID, err := s.d.Messages.EmailsFor(ctx, ids)
	if err != nil {
		return err
	}
	for i := range list {
		if e, ok := byID[list[i].ID]; ok {
			list[i].Email = &e
		}
	}
	return nil
}

// EmailHTML returns the sanitized HTML of a mail the person of ctx may read (spec 0035
// §7). domain.ErrNotFound when the message has none or its conversation is not visible.
func (s *Service) EmailHTML(ctx context.Context, conversation, message uuid.UUID) (string, bool, error) {
	a, err := s.d.Auth.Read(ctx)
	if err != nil {
		return "", false, err
	}
	var html string
	var remote bool
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		c, err := s.d.Repo.Get(ctx, conversation)
		if err != nil {
			return err
		}
		if err := s.visible(ctx, a, c); err != nil {
			return err
		}
		conv, h, r, err := s.d.Messages.EmailHTML(ctx, message)
		if err != nil {
			return err
		}
		if conv != conversation || h == "" {
			return domain.ErrNotFound
		}
		html, remote = h, r
		return nil
	})
	return html, remote, err
}

type noAutomationKey struct{}

// withoutAutomation marks ctx so the changes made in it trigger no automation rule: an
// automatic reply or a bounce must not get an automatic answer (spec 0035 §15 P8).
func withoutAutomation(ctx context.Context) context.Context {
	return context.WithValue(ctx, noAutomationKey{}, true)
}

func automationOff(ctx context.Context) bool {
	off, _ := ctx.Value(noAutomationKey{}).(bool)
	return off
}
