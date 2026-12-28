package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	"github.com/Olmedo1996/omni/internal/platform/audit"
)

// ChangeRequest is an edit or a deletion of a message omni sent, for its provider (spec
// 0055): the message ProviderMessageID of the contact's chat takes Body (an edit) or goes.
type ChangeRequest struct {
	ConnectionID      uuid.UUID
	Provider          string
	ContactRef        string
	ProviderMessageID string
	Body              string
	Format            domain.BodyFormat
}

// MessageChanger edits and deletes at the provider a message it already took (a network
// call, never in a transaction). A refusal retrying cannot fix wraps
// domain.ErrPermanentDelivery (a *domain.PermanentError carries the provider's code);
// domain.ErrCredentialsInvalid says the channel's credentials were refused; anything else
// means the provider could not be reached.
type MessageChanger interface {
	EditSent(ctx context.Context, r ChangeRequest) error
	DeleteSent(ctx context.Context, r ChangeRequest) error
}

// ChangeRejectedError is the provider's refusal of an edit or a deletion: omni changed
// nothing (spec 0055 §4). Code is the provider's reason, never its text.
type ChangeRejectedError struct{ Code string }

func (e *ChangeRejectedError) Error() string {
	return "conversations: the channel refused the change (" + e.Code + ")"
}

// EditInput is a new text for a message: Version is the edit version the person read.
type EditInput struct {
	Body    string
	Format  domain.BodyFormat
	Version int32
}

// Events of message changes that outgoing webhooks hear (spec 0055 §7).
const (
	WebhookMessageUpdated = "message.updated"
	WebhookMessageDeleted = "message.deleted"
)

// change is what an edit or a deletion read in its first transaction.
type change struct {
	m        domain.Message
	c        domain.Conversation
	provider string
	action   domain.ChangeAction
	req      ChangeRequest
}

// target reads a message of a conversation the person can see, with its files, and what
// the channel lets the company change.
func (s *Service) target(ctx context.Context, a Actor, conversation, message uuid.UUID) (change, ChannelCaps, error) {
	var ch change
	c, err := s.d.Repo.Get(ctx, conversation)
	if err != nil {
		return ch, ChannelCaps{}, err
	}
	if err := s.visible(ctx, a, c); err != nil {
		return ch, ChannelCaps{}, err
	}
	m, err := s.d.Messages.Get(ctx, message)
	if err != nil {
		return ch, ChannelCaps{}, err
	}
	if m.ConversationID != c.ID {
		return ch, ChannelCaps{}, domain.ErrNotFound
	}
	if err := s.withFile(ctx, a.TenantID, &m); err != nil {
		return ch, ChannelCaps{}, err
	}
	conn, provider, err := s.d.Inboxes.Channel(ctx, c.InboxID)
	if err != nil {
		return ch, ChannelCaps{}, err
	}
	ch = change{m: m, c: c, provider: provider}
	ch.req = ChangeRequest{ConnectionID: conn, Provider: provider}
	if m.ProviderMessageID != nil {
		ch.req.ProviderMessageID = *m.ProviderMessageID
	}
	ref, _, err := s.d.Contacts.ReplyTarget(ctx, c.ContactID, conn)
	switch {
	case errors.Is(err, domain.ErrNotFound):
	case err != nil:
		return ch, ChannelCaps{}, err
	}
	ch.req.ContactRef = ref
	return ch, s.caps(provider), nil
}

// providerChange calls the provider for an edit or a deletion and turns its answer into an
// error of the API.
func (s *Service) providerChange(ctx context.Context, ch change, edit bool) error {
	if s.d.Changer == nil {
		if edit {
			return domain.ErrEditUnsupported
		}
		return domain.ErrDeleteUnsupported
	}
	var err error
	if edit {
		err = s.d.Changer.EditSent(ctx, ch.req)
	} else {
		err = s.d.Changer.DeleteSent(ctx, ch.req)
	}
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrCredentialsInvalid), errors.Is(err, domain.ErrNotConnected):
		return err
	case errors.Is(err, domain.ErrPermanentDelivery):
		code := "rejected"
		var pe *domain.PermanentError
		if errors.As(err, &pe) && pe.Code != "" && len(pe.Code) <= domain.MaxFailureCodeLen {
			code = pe.Code
		}
		return &ChangeRejectedError{Code: code}
	}
	s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "conversations: provider did not take a message change",
		slog.String("provider", ch.provider), slog.Bool("edit", edit), slog.String("error", err.Error()))
	return domain.ErrProviderUnavailable
}

// EditMessage changes the text of the person's own message or note (spec 0055): in omni,
// and first at the provider when the channel edits. The earlier text is kept.
//
// Errors: domain.ErrNotFound, ErrInvalidMessage, ErrNotAuthor, ErrEditUnsupported,
// ErrEditExpired, ErrMessagePending, ErrVersionConflict, ErrProviderUnavailable,
// ErrCredentialsInvalid, *ChangeRejectedError.
func (s *Service) EditMessage(ctx context.Context, conversation, message uuid.UUID, in EditInput) (domain.Message, error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return domain.Message{}, err
	}
	if domain.ValidateBody(in.Body) != nil || (in.Format != "" && !in.Format.Valid()) || in.Version < 1 {
		return domain.Message{}, domain.ErrInvalidMessage
	}
	ctx = ctxTenant(ctx, a)
	var (
		ch    change
		same  bool
		kinds []string
	)
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var caps ChannelCaps
		var err error
		if ch, caps, err = s.target(ctx, a, conversation, message); err != nil {
			return err
		}
		// Spec 0066: the new text is hidden before it reaches the channel or the database.
		if kinds, err = s.redact(ctx, &in.Body, nil); err != nil {
			return err
		}
		one := []domain.Message{ch.m}
		if err := s.withOptions(ctx, one); err != nil {
			return err
		}
		ch.m = one[0]
		if ch.action, err = domain.CanEdit(ch.m, a.UserID, caps.Change, s.d.Clock.Now()); err != nil {
			return err
		}
		if ch.m.EditVersion != in.Version {
			return domain.ErrVersionConflict
		}
		if ch.m.Kind == domain.KindMessage && caps.MaxTextLength > 0 && utf8.RuneCountInString(in.Body) > caps.MaxTextLength {
			return domain.ErrInvalidMessage
		}
		same = ch.m.Body == in.Body && ch.m.Format.OrText() == in.Format.OrText()
		ch.req.Body, ch.req.Format = in.Body, in.Format.OrText()
		return nil
	})
	if err != nil {
		observeChange(ctx, "edit", ch.provider, err)
		return domain.Message{}, err
	}
	if same {
		return ch.m, nil
	}
	if ch.action == domain.ChangeProvider {
		if err := s.providerChange(ctx, ch, true); err != nil {
			observeChange(ctx, "edit", ch.provider, err)
			return domain.Message{}, err
		}
	}
	var out domain.Message
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		m, err := s.d.Messages.Lock(ctx, message)
		if err != nil {
			return err
		}
		if m.EditVersion != in.Version || m.Deleted() {
			return domain.ErrVersionConflict
		}
		now := s.d.Clock.Now()
		if err := s.d.Messages.InsertVersion(ctx, m.ID, domain.Version{ID: s.d.IDs.New(), Body: m.Body, Format: m.Format, CreatedAt: now}); err != nil {
			return err
		}
		if out, err = s.d.Messages.Edit(ctx, m.ID, in.Version, in.Body, in.Format.OrText(), mergeKinds(m.Redactions, kinds), now); err != nil {
			return err
		}
		if err := s.auditChange(ctx, "message.edited", ch); err != nil {
			return err
		}
		if err := s.publishChange(ctx, WebhookMessageUpdated, ch.c, out); err != nil {
			return err
		}
		if err := s.lastMessageChanged(ctx, ch.c, out); err != nil {
			return err
		}
		if err := s.announce(ctx, NoticeMessageUpdated, ch.c, &out); err != nil {
			return err
		}
		return s.withFile(ctx, a.TenantID, &out)
	})
	observeChange(ctx, "edit", ch.provider, err)
	return out, err
}

// DeleteMessage takes back a message or note (spec 0055): its author, or an administrator,
// first at the provider when the channel deletes. Its text and files go; it stays as
// deleted. Deleting it again changes nothing.
//
// Errors: domain.ErrNotFound, ErrNotAuthor, ErrDeleteUnsupported, ErrDeleteExpired,
// ErrMessagePending, ErrProviderUnavailable, ErrCredentialsInvalid, *ChangeRejectedError.
func (s *Service) DeleteMessage(ctx context.Context, conversation, message uuid.UUID) error {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return err
	}
	ctx = ctxTenant(ctx, a)
	var (
		ch   change
		done bool
	)
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var caps ChannelCaps
		var err error
		if ch, caps, err = s.target(ctx, a, conversation, message); err != nil {
			return err
		}
		if ch.m.Deleted() {
			done = true
			return nil
		}
		ch.action, err = domain.CanDelete(ch.m, a.UserID, a.Admin, caps.Change, s.d.Clock.Now())
		return err
	})
	if err != nil || done {
		if err != nil {
			observeChange(ctx, "delete", ch.provider, err)
		}
		return err
	}
	if ch.action == domain.ChangeProvider {
		if err := s.providerChange(ctx, ch, false); err != nil {
			observeChange(ctx, "delete", ch.provider, err)
			return err
		}
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		by := &a.UserID
		if a.UserID == uuid.Nil {
			by = nil
		}
		m, ok, err := s.d.Messages.DeleteContent(ctx, message, by, s.d.Clock.Now())
		if err != nil || !ok {
			return err
		}
		if s.d.Files != nil {
			if err := s.d.Files.RemoveForMessage(ctx, a.TenantID, m.ID); err != nil {
				return err
			}
		}
		if err := s.auditChange(ctx, "message.deleted", ch); err != nil {
			return err
		}
		if err := s.publishChange(ctx, WebhookMessageDeleted, ch.c, m); err != nil {
			return err
		}
		if err := s.lastMessageChanged(ctx, ch.c, m); err != nil {
			return err
		}
		return s.announce(ctx, NoticeMessageUpdated, ch.c, &m)
	})
	observeChange(ctx, "delete", ch.provider, err)
	return err
}

// Versions are the earlier texts of a message of a conversation the person can see, oldest
// first (spec 0055 §7). What the contact took back is only for administrators.
func (s *Service) Versions(ctx context.Context, conversation, message uuid.UUID) ([]domain.Version, error) {
	a, err := s.d.Auth.Read(ctx)
	if err != nil {
		return nil, err
	}
	ctx = ctxTenant(ctx, a)
	var out []domain.Version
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
		out, err = s.d.Messages.Versions(ctx, m.ID, a.Admin)
		return err
	})
	return out, err
}

// MarkDeleted empties the message of the contact the provider says was deleted (spec 0051
// §5.3), in the transaction of ctx. Its last text stays for administrators (spec 0055 §5).
// A message omni never stored is no error: there is nothing to delete.
func (s *Service) MarkDeleted(ctx context.Context, connection uuid.UUID, providerID string) error {
	m, err := s.d.Messages.ByProviderID(ctx, connection, providerID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	if m, err = s.d.Messages.Lock(ctx, m.ID); err != nil {
		return err
	}
	if m.Direction != domain.DirectionIncoming || m.Deleted() {
		return nil
	}
	now := s.d.Clock.Now()
	if strings.TrimSpace(m.Body) != "" {
		v := domain.Version{ID: s.d.IDs.New(), Body: m.Body, Format: m.Format, Retracted: true, CreatedAt: now}
		if err := s.d.Messages.InsertVersion(ctx, m.ID, v); err != nil {
			return err
		}
	}
	m, ok, err := s.d.Messages.MarkDeleted(ctx, m.ID, now)
	if err != nil || !ok {
		return err
	}
	c, err := s.d.Repo.Get(ctx, m.ConversationID)
	if err != nil {
		return err
	}
	if err := s.publishChange(ctx, WebhookMessageDeleted, c, m); err != nil {
		return err
	}
	return s.announce(ctx, NoticeMessageUpdated, c, &m)
}

// ApplyIncomingEdit stores the contact's new text of a message (a Telegram edit, spec 0055
// §5), in the transaction of ctx, keeping the earlier one. The same text again (the
// provider sent the update twice) changes nothing; a message omni does not have is no error.
// redacted are the kinds of data the channel already hid in body (spec 0066).
func (s *Service) ApplyIncomingEdit(ctx context.Context, connection uuid.UUID, providerID, body string, redacted []string) error {
	if strings.TrimSpace(body) == "" || utf8.RuneCountInString(body) > domain.MaxBodyLen {
		return nil
	}
	m, err := s.d.Messages.ByProviderID(ctx, connection, providerID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	if m, err = s.d.Messages.Lock(ctx, m.ID); err != nil {
		return err
	}
	kinds, err := s.redact(ctx, &body, nil)
	if err != nil {
		return err
	}
	kinds = mergeKinds(redacted, kinds)
	if m.Direction != domain.DirectionIncoming || m.Deleted() || m.Body == body {
		return nil
	}
	now := s.d.Clock.Now()
	if err := s.d.Messages.InsertVersion(ctx, m.ID, domain.Version{ID: s.d.IDs.New(), Body: m.Body, Format: m.Format, CreatedAt: now}); err != nil {
		return err
	}
	out, err := s.d.Messages.Edit(ctx, m.ID, m.EditVersion, body, domain.FormatText, mergeKinds(m.Redactions, kinds), now)
	if err != nil {
		return err
	}
	c, err := s.d.Repo.Get(ctx, m.ConversationID)
	if err != nil {
		return err
	}
	if err := s.publishChange(ctx, WebhookMessageUpdated, c, out); err != nil {
		return err
	}
	if err := s.lastMessageChanged(ctx, c, out); err != nil {
		return err
	}
	observeChange(ctx, "incoming_edit", "", nil)
	return s.announce(ctx, NoticeMessageUpdated, c, &out)
}

// lastMessageChanged refreshes the preview of the list when the changed message is the
// conversation's last one. The conversation keeps its activity time: nothing new was said.
func (s *Service) lastMessageChanged(ctx context.Context, c domain.Conversation, m domain.Message) error {
	if m.Kind != domain.KindMessage || m.Seq < c.LastSeq {
		return nil
	}
	return s.d.Repo.SetLastMessage(ctx, c.ID, domain.MessagePreview(plainBody(m), m.ContentType), string(m.Direction), false, s.d.Clock.Now())
}

// auditChange records an edit or a deletion of the team, without the text (spec 0055 §10).
func (s *Service) auditChange(ctx context.Context, action string, ch change) error {
	return audit.Record(ctx, audit.Event{
		Action: action, TargetType: audit.TargetMessage, TargetID: ch.m.ID, TargetLabel: fmt.Sprintf("#%d", ch.c.Number),
		Changes: []audit.Change{
			{Field: "conversation_id", New: ch.c.ID.String()},
			{Field: "kind", New: string(ch.m.Kind)},
			{Field: "channel", New: ch.provider},
		},
	})
}

// publishChange tells the webhooks about an edited or deleted message. Notes never go out.
func (s *Service) publishChange(ctx context.Context, event string, c domain.Conversation, m domain.Message) error {
	if s.webhooks == nil || m.Kind != domain.KindMessage {
		return nil
	}
	want, err := s.webhooks.Wants(ctx, event)
	if err != nil || !want {
		return err
	}
	ct := m.ContentType
	if ct == "" {
		ct = domain.ContentText
	}
	return s.webhooks.Publish(ctx, event, c.InboxID, map[string]any{
		"conversation": toWebhookConversation(c),
		"message": WebhookMessage{
			ID: m.ID, ConversationID: m.ConversationID, Direction: string(m.Direction), SenderType: m.SenderType,
			SenderID: m.SenderID, Body: m.Body, ContentType: ct, CreatedAt: m.CreatedAt.UTC(),
		},
	})
}
