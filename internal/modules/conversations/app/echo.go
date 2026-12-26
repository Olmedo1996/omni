package app

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// EchoMessage is a message the company's account sent from the provider's own app, outside
// omni (spec 0051 §5.4), already known not to be one of omni's sends.
type EchoMessage struct {
	Inbox, Contact, Connection uuid.UUID
	ProviderMessageID, Body    string
	ContentType                string
	Files                      []IncomingFile
	Accept                     []string
}

// IsOwnEcho reports whether an echo is the copy of a message omni sent: one stored with the
// provider id, or (before the send stored it) the omni message the echo names, an outgoing
// message of the same connection.
func (s *Service) IsOwnEcho(ctx context.Context, connection uuid.UUID, providerID, echoOf string) (bool, error) {
	_, err := s.d.Messages.ByProviderID(ctx, connection, providerID)
	switch {
	case err == nil:
		return true, nil
	case !errors.Is(err, domain.ErrNotFound):
		return false, err
	}
	id, ok := strings.CutPrefix(echoOf, domain.EchoPrefix)
	if !ok {
		return false, nil
	}
	mid, err := uuid.Parse(id)
	if err != nil {
		return false, nil
	}
	m, err := s.d.Messages.Get(ctx, mid)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return false, nil
	case err != nil:
		return false, err
	}
	return m.Direction == domain.DirectionOutgoing && m.ConnectionID != nil && *m.ConnectionID == connection, nil
}

// RecordEcho stores a message of the channel in the conversation of the contact: the active
// one, else the last one, else a new one. It reopens nothing, starts no rule, assignment or
// SLA, and is no answer of the team in the reports. It is idempotent per provider id.
func (s *Service) RecordEcho(ctx context.Context, in EchoMessage) (domain.Message, bool, error) {
	if in.ContentType == "" {
		in.ContentType = domain.ContentText
	}
	if !domain.ValidIncomingContent(in.ContentType) || in.ProviderMessageID == "" || len(in.Files) > domain.MaxFiles ||
		utf8.RuneCountInString(in.Body) > domain.MaxBodyLen {
		return domain.Message{}, false, domain.ErrInvalidMessage
	}
	if strings.TrimSpace(in.Body) == "" {
		in.Body = ""
	}
	if in.ContentType == domain.ContentText && in.Body == "" {
		return domain.Message{}, false, domain.ErrInvalidMessage
	}
	if prev, err := s.d.Messages.ByProviderID(ctx, in.Connection, in.ProviderMessageID); err == nil {
		return prev, false, nil
	} else if !errors.Is(err, domain.ErrNotFound) {
		return domain.Message{}, false, err
	}
	c, err := s.echoConversation(ctx, in.Inbox, in.Contact)
	if err != nil {
		return domain.Message{}, false, err
	}
	now := s.d.Clock.Now()
	seq, err := s.d.Messages.AllocateSeq(ctx, c.ID, false, now)
	if err != nil {
		return domain.Message{}, false, err
	}
	conn, pid := in.Connection, in.ProviderMessageID
	m, err := s.d.Messages.Insert(ctx, domain.Message{
		ID: s.d.IDs.New(), ConversationID: c.ID, Seq: seq, Direction: domain.DirectionOutgoing,
		Kind: domain.KindMessage, Body: in.Body, Format: domain.FormatText, SenderType: domain.ActorChannel,
		ConnectionID: &conn, ProviderMessageID: &pid, Delivery: domain.DeliverySent, ContentType: in.ContentType,
		CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		return domain.Message{}, false, err
	}
	if err := s.recordFiles(ctx, m, IncomingMessage{Inbox: in.Inbox, Connection: in.Connection, Files: in.Files, Accept: in.Accept}); err != nil {
		return domain.Message{}, false, err
	}
	if err := s.d.Repo.SetLastMessage(ctx, c.ID, domain.MessagePreview(m.Body, m.ContentType), string(domain.DirectionOutgoing), false, now); err != nil {
		return domain.Message{}, false, err
	}
	return m, true, s.announce(ctx, NoticeMessageCreated, c, &m)
}

func (s *Service) echoConversation(ctx context.Context, inbox, contact uuid.UUID) (domain.Conversation, error) {
	if _, ok := ptenancy.TenantID(ctx); !ok {
		return domain.Conversation{}, ptenancy.ErrNoTenant
	}
	if err := s.d.Repo.LockPair(ctx, inbox, contact); err != nil {
		return domain.Conversation{}, err
	}
	c, err := s.d.Repo.ActiveForPair(ctx, inbox, contact)
	if !errors.Is(err, domain.ErrNotFound) {
		return c, err
	}
	c, err = s.d.Repo.LastResolvedForPair(ctx, inbox, contact)
	if !errors.Is(err, domain.ErrNotFound) {
		return c, err
	}
	// The company wrote first, from the provider's app: a new conversation, for the team.
	o, err := s.findOrCreate(ctx, inbox, contact, domain.ActorSystem, nil)
	if err != nil {
		return domain.Conversation{}, err
	}
	return o.Conversation, s.announce(ctx, NoticeConversationCreated, o.Conversation, nil)
}

// MarkDeleted empties the message of the contact the provider says was deleted (spec 0051
// §5.3). A message omni never stored is no error: there is nothing to delete.
func (s *Service) MarkDeleted(ctx context.Context, connection uuid.UUID, providerID string) error {
	m, ok, err := s.d.Messages.MarkDeleted(ctx, connection, providerID, s.d.Clock.Now())
	if err != nil || !ok {
		return err
	}
	return s.announceMessage(ctx, NoticeMessageUpdated, m)
}
