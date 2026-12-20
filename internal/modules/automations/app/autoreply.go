package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/automations/domain"
)

// Kinds of automatic reply (§5.7); also the label the conversation shows as the sender.
const (
	ReplyGreeting    = "greeting"
	ReplyOutOfOffice = "out_of_office"
)

// replyIndex keeps the client ids of the two replies of one message apart.
var replyIndex = map[string]int{ReplyGreeting: 0, ReplyOutOfOffice: 1}

// quietAfterTeam: no out-of-office message while somebody of the team wrote this recently
// (§4, like Chatwoot).
const quietAfterTeam = 5 * time.Minute

// autoReply sends the greeting and the out-of-office message of the inbox for a message of
// the contact, each at most once (§4, §6).
func (s *Service) autoReply(ctx context.Context, t Trigger) error {
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.d.Conversations.Lock(ctx, t.ConversationID); err != nil {
			return err
		}
		cf, err := s.d.Conversations.Facts(ctx, t.ConversationID, t.MessageID)
		if err != nil {
			return err
		}
		a, loc, err := s.schedule(ctx, cf.InboxID)
		if err != nil {
			return err
		}
		now := s.now()
		if a.Greeting != "" && cf.FirstReplyAt == nil && cf.LastTeamMessageAt == nil {
			if err := s.sendReply(ctx, t, cf, ReplyGreeting, a.Greeting, domain.Today(now, loc)); err != nil {
				return err
			}
		}
		recent := cf.LastTeamMessageAt != nil && now.Sub(*cf.LastTeamMessageAt) < quietAfterTeam
		if a.OutOfOffice != "" && len(a.Hours) == 7 && !a.Hours.Inside(now, loc) && !recent {
			if err := s.sendReply(ctx, t, cf, ReplyOutOfOffice, a.OutOfOffice, domain.Today(now, loc)); err != nil {
				return err
			}
		}
		return nil
	})
}

// sendReply claims the reply for the conversation (and day) and sends it; a reply that
// cannot go (window closed, blocked contact) stays claimed and is not tried again.
func (s *Service) sendReply(ctx context.Context, t Trigger, cf ConversationFacts, kind, text string, day time.Time) error {
	ok, err := s.d.Repo.ClaimAutoReply(ctx, cf.ID, kind, day)
	if err != nil || !ok {
		return err
	}
	v, err := s.values(ctx, cf, text)
	if err != nil {
		return err
	}
	step := Step{Kind: StepSendMessage, Body: s.d.Texts.Render(text, v), ClientMessageID: clientID(uuid.Nil, t.EventID, replyIndex[kind])}
	res, err := s.d.Conversations.Apply(ctx, Run{RuleName: kind, Depth: t.Depth}, cf.ID, []Step{step})
	if err != nil {
		return err
	}
	if len(res) == 1 && res[0].Applied {
		autoReplies.Add(ctx, 1, metricAttrs(kind, "sent"))
	} else {
		autoReplies.Add(ctx, 1, metricAttrs(kind, "skipped"))
	}
	return nil
}

// GetAutoReplies returns the business hours and automatic replies of an inbox.
func (s *Service) GetAutoReplies(ctx context.Context, inbox uuid.UUID) (domain.AutoReplies, error) {
	if _, err := s.d.Auth.Authorize(ctx); err != nil {
		return domain.AutoReplies{}, err
	}
	var out domain.AutoReplies
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.inboxExists(ctx, inbox); err != nil {
			return err
		}
		var err error
		out, err = s.d.Repo.AutoReplies(ctx, inbox)
		return err
	})
	return out, err
}

// SaveAutoReplies stores the business hours and automatic replies of an inbox at the
// version the person read (0 for an inbox that has none yet).
func (s *Service) SaveAutoReplies(ctx context.Context, inbox uuid.UUID, a domain.AutoReplies) (domain.AutoReplies, error) {
	act, err := s.d.Auth.Authorize(ctx)
	if err != nil {
		return domain.AutoReplies{}, err
	}
	a, err = a.Normalize(func(name string) error { _, err := time.LoadLocation(name); return err })
	if err != nil {
		return domain.AutoReplies{}, err
	}
	var out domain.AutoReplies
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.inboxExists(ctx, inbox); err != nil {
			return err
		}
		var err error
		out, err = s.d.Repo.SaveAutoReplies(ctx, inbox, a, act.UserID, s.now())
		return err
	})
	if err == nil {
		s.audit(ctx, act, "automation.auto_replies_saved", inbox, out.Version)
	}
	return out, err
}

func (s *Service) inboxExists(ctx context.Context, inbox uuid.UUID) error {
	missing, err := s.d.References.Missing(ctx, domain.References{Inboxes: []uuid.UUID{inbox}})
	if err != nil {
		return err
	}
	if missing[inbox] {
		return domain.ErrNotFound
	}
	return nil
}

// WorkingTime returns how to count the seconds of a span that fall in the business hours of
// the inbox, in its time zone (spec 0033 §5.3), read in the transaction of ctx. An inbox
// without hours is always open.
func (s *Service) WorkingTime(ctx context.Context, inbox uuid.UUID) (func(from, to time.Time) float64, error) {
	a, loc, err := s.schedule(ctx, inbox)
	if err != nil {
		return nil, err
	}
	return func(from, to time.Time) float64 { return a.Hours.WorkingSeconds(from, to, loc) }, nil
}

// BusinessClock returns the clock of the business hours of the inbox, in its time zone, read
// in the transaction of ctx (spec 0034 §5.4): when a number of business seconds have passed,
// and how many passed between two instants. An inbox without hours is always open.
func (s *Service) BusinessClock(ctx context.Context, inbox uuid.UUID) (func(from time.Time, seconds float64) (time.Time, bool), func(from, to time.Time) float64, error) {
	a, loc, err := s.schedule(ctx, inbox)
	if err != nil {
		return nil, nil, err
	}
	return func(from time.Time, seconds float64) (time.Time, bool) {
			return a.Hours.AddWorkingSeconds(from, seconds, loc)
		},
		func(from, to time.Time) float64 { return a.Hours.WorkingSeconds(from, to, loc) }, nil
}
