package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// BusinessReaction is the company's reaction to a message with the state of its send.
type BusinessReaction struct {
	ID, MessageID uuid.UUID
	Emoji         string
	// SentEmoji is what the provider last took ("" before the first send).
	SentEmoji   string
	ProviderID  string
	Delivery    domain.ReactionDelivery
	FailureCode string
}

// ReactionRepository stores reactions (spec 0045), in the transaction of ctx.
type ReactionRepository interface {
	// For returns the reactions shown on the messages (removed ones left out), oldest first.
	For(ctx context.Context, messages []uuid.UUID) (map[uuid.UUID][]domain.Reaction, error)
	// SetContact stores the contact's reaction (emoji "" removes it) unless a newer one is
	// stored; false when nothing changed.
	SetContact(ctx context.Context, message, conversation uuid.UUID, emoji string, at, now time.Time) (bool, error)
	// SetUser stores (emoji "" deletes) the reaction of one person of the team; false when
	// nothing changed.
	SetUser(ctx context.Context, message, conversation, user uuid.UUID, emoji string, now time.Time) (bool, error)
	// SetBusiness stores the company's reaction, put by user; deliver marks it to send.
	SetBusiness(ctx context.Context, message, conversation, user uuid.UUID, emoji string, deliver bool, now time.Time) error
	// LockBusiness locks the company's reaction to a message, or domain.ErrNotFound.
	LockBusiness(ctx context.Context, message uuid.UUID) (BusinessReaction, error)
	// MarkSent records what reached the provider; the reaction stays pending if it changed meanwhile.
	MarkSent(ctx context.Context, id uuid.UUID, sent, providerID string, now time.Time) (BusinessReaction, error)
	MarkFailed(ctx context.Context, id uuid.UUID, code string, now time.Time) error
	// ByProviderID is the company's reaction whose last send has that provider id on the
	// connection, or domain.ErrNotFound.
	ByProviderID(ctx context.Context, connection uuid.UUID, providerID string) (BusinessReaction, error)
}

// ReactionRequest is the company's reaction to send: the provider puts Emoji on the
// message ProviderMessageID of the contact's chat ("" removes it).
type ReactionRequest struct {
	ConnectionID      uuid.UUID
	Provider          string
	ContactRef        string
	ProviderMessageID string
	Emoji             string
}

// Reactor sends the company's reaction to the provider (a network call, never in a
// transaction). It returns the provider's id of the reaction when it has one. A failure
// retrying cannot fix wraps domain.ErrPermanentDelivery; anything else is retried, since
// setting a reaction again is harmless.
type Reactor interface {
	React(ctx context.Context, r ReactionRequest) (providerID string, err error)
}

// ReactionEnqueuer queues the send of the company's reaction to a message, in the
// transaction of ctx.
type ReactionEnqueuer interface {
	EnqueueReaction(ctx context.Context, tenantID, messageID uuid.UUID) error
}

// reactionKind is which reaction a person's choice is: the company's, sent to the contact,
// or the person's own, seen only in the panel.
func (s *Service) reactionKind(ctx context.Context, c domain.Conversation, m domain.Message) (business bool, caps ChannelCaps, err error) {
	if m.Kind == domain.KindNote {
		return false, ChannelCaps{}, nil
	}
	_, provider, err := s.d.Inboxes.Channel(ctx, c.InboxID)
	if err != nil {
		return false, ChannelCaps{}, err
	}
	caps = s.caps(provider)
	return caps.Reactions, caps, nil
}

// React puts, changes or removes (emoji "") the person's reaction to a message of a
// conversation they can see (spec 0045). On a message of the contact in a channel with
// reactions it is the company's reaction, sent to the contact; on a note or a channel
// without reactions it is the person's own. It returns the reactions of the message.
//
// Errors: domain.ErrNotFound, domain.ErrInvalidReaction, *domain.ReactionUnavailableError,
// domain.ErrContactBlocked.
func (s *Service) React(ctx context.Context, conversation, message uuid.UUID, emoji string) ([]domain.Reaction, error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return nil, err
	}
	if !domain.ValidReaction(emoji) {
		return nil, domain.ErrInvalidReaction
	}
	if s.d.Reactions == nil {
		return nil, domain.ErrCapabilityUnsupported
	}
	ctx = ctxTenant(ctx, a)
	var out []domain.Reaction
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.Get(ctx, conversation)
		if err != nil {
			return err
		}
		if err := s.visible(ctx, a, c); err != nil {
			return err
		}
		m, err := s.d.Messages.Get(ctx, message)
		if err != nil {
			return err
		}
		if m.ConversationID != c.ID {
			return domain.ErrNotFound
		}
		business, caps, err := s.reactionKind(ctx, c, m)
		if err != nil {
			return err
		}
		now := s.d.Clock.Now()
		changed := true
		if !business {
			if changed, err = s.d.Reactions.SetUser(ctx, m.ID, c.ID, a.UserID, emoji, now); err != nil {
				return err
			}
		} else {
			deliver, err := s.canReact(ctx, c, m, caps, emoji != "")
			if err != nil {
				return err
			}
			if err := s.d.Reactions.SetBusiness(ctx, m.ID, c.ID, a.UserID, emoji, deliver, now); err != nil {
				return err
			}
			if deliver {
				if err := s.d.ReactionJobs.EnqueueReaction(ctx, a.TenantID, m.ID); err != nil {
					return err
				}
			}
		}
		if changed {
			if err := s.announce(ctx, NoticeMessageUpdated, c, &m); err != nil {
				return err
			}
		}
		byMessage, err := s.d.Reactions.For(ctx, []uuid.UUID{m.ID})
		out = byMessage[m.ID]
		return err
	})
	return out, err
}

// canReact checks that the company's reaction can go to the contact now (spec 0045 §4)
// and says whether it must be sent to a provider. A removal is always allowed.
func (s *Service) canReact(ctx context.Context, c domain.Conversation, m domain.Message, caps ChannelCaps, adding bool) (bool, error) {
	if m.Direction != domain.DirectionIncoming {
		return false, &domain.ReactionUnavailableError{Reason: domain.ReactionOwnMessage}
	}
	deliver := !caps.ReactionsLocal
	if !adding {
		return deliver, nil
	}
	if ok, err := s.d.Contacts.Writable(ctx, c.ContactID); err != nil {
		return false, err
	} else if !ok {
		return false, domain.ErrContactBlocked
	}
	if deliver && (m.ProviderMessageID == nil || *m.ProviderMessageID == "") {
		return false, &domain.ReactionUnavailableError{Reason: domain.ReactionNotSent}
	}
	now := s.d.Clock.Now()
	if caps.ReactionMaxAge > 0 && now.Sub(m.CreatedAt) > caps.ReactionMaxAge {
		return false, &domain.ReactionUnavailableError{Reason: domain.ReactionTooOld}
	}
	if caps.ReplyWindow > 0 {
		w, _, err := s.window(ctx, c)
		if err != nil {
			return false, err
		}
		if w.State == domain.WindowClosed {
			return false, &domain.ReactionUnavailableError{Reason: domain.ReactionWindowClosed}
		}
	}
	return deliver, nil
}

// ContactReact stores a reaction of the contact to a message of their conversation (emoji
// "" removes it), in the transaction of ctx. From a provider, the message is found by its
// provider id on the connection; a reaction to a message omni does not have, or that is
// not the contact's conversation, is dropped (false). No permission check: the webhook or
// the widget session proved who it is.
func (s *Service) ContactReact(ctx context.Context, connection, contact uuid.UUID, providerMessageID, emoji string, at time.Time) (bool, error) {
	if s.d.Reactions == nil || !domain.ValidReaction(emoji) {
		return false, nil
	}
	m, err := s.d.Messages.ByProviderID(ctx, connection, providerMessageID)
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return s.contactReact(ctx, contact, m, emoji, at)
}

// VisitorReact stores the reaction of a web widget visitor to a message of the company in
// one of their conversations of the inbox (emoji "" removes it), in the transaction of ctx.
//
// Errors: domain.ErrNotFound, domain.ErrInvalidReaction.
func (s *Service) VisitorReact(ctx context.Context, inbox, contact, conversation, message uuid.UUID, emoji string) error {
	if !domain.ValidReaction(emoji) {
		return domain.ErrInvalidReaction
	}
	if s.d.Reactions == nil {
		return domain.ErrCapabilityUnsupported
	}
	if _, err := s.ownConversation(ctx, inbox, contact, conversation, false); err != nil {
		return err
	}
	m, err := s.d.Messages.Get(ctx, message)
	if err != nil {
		return err
	}
	if m.ConversationID != conversation || m.Kind != domain.KindMessage || m.Direction != domain.DirectionOutgoing {
		return domain.ErrNotFound
	}
	_, err = s.contactReact(ctx, contact, m, emoji, s.d.Clock.Now())
	return err
}

func (s *Service) contactReact(ctx context.Context, contact uuid.UUID, m domain.Message, emoji string, at time.Time) (bool, error) {
	if m.Kind != domain.KindMessage {
		return false, nil
	}
	c, err := s.d.Repo.Get(ctx, m.ConversationID)
	if err != nil {
		return false, err
	}
	if c.ContactID != contact {
		return false, nil
	}
	changed, err := s.d.Reactions.SetContact(ctx, m.ID, c.ID, emoji, at, s.d.Clock.Now())
	if err != nil || !changed {
		return false, err
	}
	return true, s.announce(ctx, NoticeMessageUpdated, c, &m)
}

// maxReactionRounds bounds how many times one job sends a reaction that keeps changing
// while it is sent; the last change then waits for the retry.
const maxReactionRounds = 5

// errReactionChanged: the reaction changed while it was sent; send it again.
var errReactionChanged = errors.New("conversations: the reaction changed while it was sent")

// SendReaction sends the company's reaction to a message to its provider (the job of
// EnqueueReaction). The network call happens outside any transaction. It is idempotent:
// a reaction no longer pending is left alone, and one that changed while it was sent is
// sent again. A permanent failure marks it failed; any other error is returned so River
// retries.
func (s *Service) SendReaction(ctx context.Context, tenantID, messageID uuid.UUID) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenantID {
		return domain.ErrJobTenantMismatch
	}
	if s.d.Reactor == nil || s.d.Reactions == nil {
		return errors.New("conversations: no reactor to send the reaction")
	}
	for range maxReactionRounds {
		if err := s.sendReactionOnce(ctx, messageID); !errors.Is(err, errReactionChanged) {
			return err
		}
	}
	return errReactionChanged
}

func (s *Service) sendReactionOnce(ctx context.Context, messageID uuid.UUID) error {
	var (
		r    BusinessReaction
		req  ReactionRequest
		skip bool
		fail string
	)
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		r, err = s.d.Reactions.LockBusiness(ctx, messageID)
		if errors.Is(err, domain.ErrNotFound) || (err == nil && r.Delivery != domain.ReactionPending) {
			skip = true
			return nil
		} else if err != nil {
			return err
		}
		if r.Emoji == r.SentEmoji {
			// The provider already has it (removing what it never had is nothing to send).
			_, err := s.d.Reactions.MarkSent(ctx, r.ID, r.Emoji, r.ProviderID, s.d.Clock.Now())
			skip = true
			return err
		}
		m, err := s.d.Messages.Get(ctx, messageID)
		if err != nil {
			return err
		}
		c, err := s.d.Repo.Get(ctx, m.ConversationID)
		if err != nil {
			return err
		}
		conn, provider, err := s.d.Inboxes.Channel(ctx, c.InboxID)
		if err != nil {
			return err
		}
		ref, _, err := s.d.Contacts.ReplyTarget(ctx, c.ContactID, conn)
		switch {
		case errors.Is(err, domain.ErrNotFound):
			fail = "no_recipient"
		case err != nil:
			return err
		case m.ProviderMessageID == nil:
			fail = domain.ReactionNotSent
		}
		pid := ""
		if m.ProviderMessageID != nil {
			pid = *m.ProviderMessageID
		}
		req = ReactionRequest{ConnectionID: conn, Provider: provider, ContactRef: ref, ProviderMessageID: pid, Emoji: r.Emoji}
		return nil
	})
	if err != nil || skip {
		return err
	}
	if fail != "" {
		return s.reactionFailed(ctx, r.ID, messageID, fail)
	}
	providerID, derr := s.d.Reactor.React(ctx, req) // network: no transaction open
	switch {
	case derr == nil:
		return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
			after, err := s.d.Reactions.MarkSent(ctx, r.ID, req.Emoji, providerID, s.d.Clock.Now())
			if err != nil {
				return err
			}
			if after.Delivery == domain.ReactionPending {
				return errReactionChanged
			}
			return s.announceStored(ctx, messageID)
		})
	case errors.Is(derr, domain.ErrPermanentDelivery):
		code := "rejected"
		var pe *domain.PermanentError
		if errors.As(derr, &pe) && pe.Code != "" && len(pe.Code) <= domain.MaxFailureCodeLen {
			code = pe.Code
		}
		return s.reactionFailed(ctx, r.ID, messageID, code)
	}
	return fmt.Errorf("conversations: send reaction: %w", derr)
}

// GiveUpReaction marks the company's reaction failed once River stops retrying it.
func (s *Service) GiveUpReaction(ctx context.Context, tenantID, messageID uuid.UUID) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenantID {
		return domain.ErrJobTenantMismatch
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		r, err := s.d.Reactions.LockBusiness(ctx, messageID)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		if err := s.d.Reactions.MarkFailed(ctx, r.ID, "retries_exhausted", s.d.Clock.Now()); err != nil {
			return err
		}
		return s.announceStored(ctx, messageID)
	})
}

func (s *Service) reactionFailed(ctx context.Context, id, messageID uuid.UUID, code string) error {
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.d.Reactions.MarkFailed(ctx, id, code, s.d.Clock.Now()); err != nil {
			return err
		}
		return s.announceStored(ctx, messageID)
	})
}

// ApplyReactionDelivery records a delivery state the provider reported for the company's
// reaction (WhatsApp answers a reaction it could not deliver with a failed status of it),
// in the transaction of ctx. domain.ErrUnknownReaction: no reaction has that provider id.
func (s *Service) ApplyReactionDelivery(ctx context.Context, connection uuid.UUID, providerID string, r DeliveryReport) error {
	if s.d.Reactions == nil {
		return domain.ErrUnknownReaction
	}
	br, err := s.d.Reactions.ByProviderID(ctx, connection, providerID)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.ErrUnknownReaction
	} else if err != nil {
		return err
	}
	if r.State != domain.DeliveryFailed {
		return nil
	}
	code := r.Code
	if code == "" || len(code) > domain.MaxFailureCodeLen {
		code = "rejected"
	}
	if err := s.d.Reactions.MarkFailed(ctx, br.ID, code, s.d.Clock.Now()); err != nil {
		return err
	}
	return s.announceStored(ctx, br.MessageID)
}

// withReactions fills the reactions of the messages.
func (s *Service) withReactions(ctx context.Context, list []domain.Message) error {
	if s.d.Reactions == nil || len(list) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(list))
	for i, m := range list {
		ids[i] = m.ID
	}
	byMessage, err := s.d.Reactions.For(ctx, ids)
	if err != nil {
		return err
	}
	for i := range list {
		list[i].Reactions = byMessage[list[i].ID]
	}
	return nil
}

// ContactReactions are the reactions a contact sees: theirs and the company's.
func ContactReactions(rs []domain.Reaction) []domain.Reaction {
	var out []domain.Reaction
	for _, r := range rs {
		if r.Actor == domain.ReactionContact || r.Actor == domain.ReactionBusiness {
			out = append(out, r)
		}
	}
	return out
}
