package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Olmedo1996/omni/internal/platform/richtext"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// MessageRepository is the persistence of messages, in the transaction of the context.
type MessageRepository interface {
	// AllocateSeq hands out the next position of a conversation whose row the caller holds
	// locked. incoming also moves last_incoming_seq.
	AllocateSeq(ctx context.Context, conversation uuid.UUID, incoming bool, now time.Time) (int64, error)
	Insert(ctx context.Context, m domain.Message) (domain.Message, error)
	ByClientID(ctx context.Context, conversation uuid.UUID, clientID string) (domain.Message, error)
	ByProviderID(ctx context.Context, connection uuid.UUID, providerID string) (domain.Message, error)
	Get(ctx context.Context, id uuid.UUID) (domain.Message, error)
	// LastIncoming is the latest message of the contact in the conversation, or
	// domain.ErrNotFound (spec 0031).
	LastIncoming(ctx context.Context, conversation uuid.UUID) (domain.Message, error)
	// LastTeamMessageAt is when somebody of the team last wrote to the contact, or nil.
	LastTeamMessageAt(ctx context.Context, conversation uuid.UUID) (*time.Time, error)
	// WaitEpisodes are the positions where the open episodes of rules that wait start, 0 for
	// none (spec 0052 §5).
	WaitEpisodes(ctx context.Context, conversation uuid.UUID) (noTeamReply, noCustomerReply int64, err error)
	// List returns up to limit messages with seq < before (0 = from the latest), newest first.
	List(ctx context.Context, conversation uuid.UUID, before int64, limit int) ([]domain.Message, error)
	MarkDispatched(ctx context.Context, id, connection uuid.UUID, providerID string, now time.Time) error
	MarkFailed(ctx context.Context, id uuid.UUID, code string, now time.Time) error
	// Advance moves a delivery state forward; false means it was late, repeated or unknown.
	Advance(ctx context.Context, connection uuid.UUID, providerID string, to domain.Delivery, code string, now time.Time) (bool, error)
	// AdvanceUpTo moves forward every message sent to the contact on the connection between
	// since and upTo (spec 0081) and returns the ids of those that changed.
	AdvanceUpTo(ctx context.Context, connection, contact uuid.UUID, to domain.Delivery, since, upTo, now time.Time) ([]uuid.UUID, error)
	// SetPricing stores what the provider says a sent message costs (last report wins).
	SetPricing(ctx context.Context, connection uuid.UUID, providerID, category string, billable *bool, now time.Time) error
	// MarkUnknown moves a pending message to unknown (the provider may have taken it).
	MarkUnknown(ctx context.Context, id uuid.UUID, now time.Time) error
	// ReplaceUnsupported replaces the content of a message stored as unsupported; false
	// when the message is not unsupported.
	ReplaceUnsupported(ctx context.Context, id uuid.UUID, body, contentType string, loc *domain.Location, now time.Time) (domain.Message, bool, error)
	// MarkDeleted empties a message of the contact the provider says was deleted; false when
	// it is not the contact's, or it was already marked.
	MarkDeleted(ctx context.Context, id uuid.UUID, now time.Time) (domain.Message, bool, error)
	// Spec 0055. Lock holds a message for an edit or a deletion. Edit stores a new text when
	// the message is still at version (domain.ErrVersionConflict otherwise). DeleteContent
	// empties a message the team took back and drops its earlier texts; false when it was
	// already deleted. InsertVersion keeps an earlier text; Versions lists them, oldest first,
	// leaving out a text the contact took back unless admin.
	Lock(ctx context.Context, id uuid.UUID) (domain.Message, error)
	// Edit sets a new text and the whole list of hidden kinds (spec 0066).
	Edit(ctx context.Context, id uuid.UUID, version int32, body string, format domain.BodyFormat, redactions []string, now time.Time) (domain.Message, error)
	DeleteContent(ctx context.Context, id uuid.UUID, by *uuid.UUID, now time.Time) (domain.Message, bool, error)
	InsertVersion(ctx context.Context, message uuid.UUID, v domain.Version) error
	// Redact stores what a person hid by hand (spec 0066 §4.5): the new text, the whole list of
	// hidden kinds, no earlier texts, and no mail HTML when clearHTML.
	Redact(ctx context.Context, id uuid.UUID, body string, redactions []string, clearHTML bool, now time.Time) (domain.Message, error)
	// Spec 0066 §4.6. ReviewRows reads and holds the next limit messages after after (all
	// from the first when nil), with their earlier texts and mails; the setters store what the
	// review hid.
	ReviewRows(ctx context.Context, after *uuid.UUID, limit int) (ReviewRows, error)
	SetReviewed(ctx context.Context, id uuid.UUID, body string, redactions []string, now time.Time) (domain.Message, error)
	SetReviewedVersion(ctx context.Context, id uuid.UUID, body string) error
	SetReviewedEmail(ctx context.Context, message uuid.UUID, subject string, html *string) error
	Versions(ctx context.Context, message uuid.UUID, admin bool) ([]domain.Version, error)
	// SetContentType changes what a message holds (an outgoing message takes the kind of its first file).
	SetContentType(ctx context.Context, id uuid.UUID, contentType string, now time.Time) error
	// InsertComment stores the post side of a comment (spec 0061); a repeat changes nothing.
	InsertComment(ctx context.Context, messageID uuid.UUID, c domain.Comment) error
	// CommentsFor returns the post side of the messages that are comments.
	CommentsFor(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]domain.Comment, error)
	// LockComment reads the post side of a comment for update; domain.ErrNotFound when the
	// message is not one.
	LockComment(ctx context.Context, messageID uuid.UUID) (domain.Comment, error)
	// ClaimPrivateReply ties the private reply to the comment; false when it already had one.
	ClaimPrivateReply(ctx context.Context, comment, reply uuid.UUID) (bool, error)
	// SetCommentHidden records whether the comment is hidden; false when it already was so.
	SetCommentHidden(ctx context.Context, comment uuid.UUID, hidden bool) (bool, error)
	// InsertOptions stores the options of an outgoing message (spec 0062); OptionsFor
	// returns those of the messages that have some; SetOptionsChosen records the option
	// the contact chose last; LastOutgoing is the last message sent to the contact in the
	// conversation and when (domain.ErrNotFound: none).
	InsertOptions(ctx context.Context, messageID uuid.UUID, o domain.Options) error
	OptionsFor(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]domain.Options, error)
	SetOptionsChosen(ctx context.Context, messageID uuid.UUID, key string, at time.Time) error
	LastOutgoing(ctx context.Context, conversation uuid.UUID) (uuid.UUID, time.Time, error)
	// InsertEmail stores the mail side of a message (spec 0035); a repeat changes nothing.
	InsertEmail(ctx context.Context, messageID uuid.UUID, e domain.MessageEmail) error
	// EmailsFor returns the mail side, without HTML, of the messages that have one.
	EmailsFor(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]domain.MessageEmail, error)
	// EmailHTML returns the conversation, sanitized HTML and remote-image flag of a mail.
	EmailHTML(ctx context.Context, messageID uuid.UUID) (uuid.UUID, string, bool, error)
	// LastIncomingEmail returns the contact's latest mail of a conversation.
	LastIncomingEmail(ctx context.Context, conversation uuid.UUID) (ParentEmail, error)
	// Quoted returns, of the messages of ids, who wrote them and their text (spec 0055).
	Quoted(ctx context.Context, ids []uuid.UUID) ([]domain.Message, error)
}

// Enqueuer queues the delivery of a message in the transaction of ctx.
type Enqueuer interface {
	EnqueueDelivery(ctx context.Context, tenantID, messageID uuid.UUID) error
}

// DeliveryRequest is what a provider needs to send one message.
type DeliveryRequest struct {
	ConnectionID, ContactID, MessageID uuid.UUID
	Provider                           string
	Body                               string
	// Format is how Body is written (spec 0039): each deliverer converts Markdown for its channel.
	Format domain.BodyFormat
	// ContactRef is the contact's id at the provider (the identity it wrote from last).
	ContactRef string
	// ReplyToRef is the provider's id of the message this one quotes (spec 0055), empty for
	// none or when the quoted one never went through this connection.
	ReplyToRef string
	// Template is set when the message is a provider template (spec 0020).
	Template *TemplateRef
	// Files of the message in order (spec 0029). One already sent has its provider id.
	Files []File
	// Email is the mail side of a reply in an email inbox (spec 0035), nil otherwise.
	Email *EmailDelivery
	// HumanAgent: a person answers past the channel's window, with the human agent tag
	// (spec 0051 §5.2).
	HumanAgent bool
	// Comment is set on an answer to a public comment (spec 0061); it goes to the comment,
	// not to ContactRef, and the deliverer must be a CommentDeliverer.
	Comment *CommentDelivery
	// Options are the choices of a message with options (spec 0062) on a channel with
	// buttons; on one without, Body already lists them.
	Options *OptionsDelivery
}

// TemplateRef is a provider template with the values of its body variables.
type TemplateRef struct {
	Name, Language string
	Variables      map[string]string
}

// Deliverer sends a message to the provider (a network call, never inside a transaction).
// A failure that retrying cannot fix wraps domain.ErrPermanentDelivery (a
// *domain.PermanentError carries the provider's code); domain.ErrDeliveryUnknown says the
// provider may have taken it. Anything else is retried.
type Deliverer interface {
	Deliver(ctx context.Context, r DeliveryRequest) (providerMessageID string, err error)
}

// SendInput is a message or note written by an agent, or an approved template.
type SendInput struct {
	Kind domain.MessageKind
	Body string
	// Format is how Body is written (spec 0039); empty is plain text. A template is text.
	Format          domain.BodyFormat
	ClientMessageID string
	// LastSeenSeq is the last contact message the composer had on screen. When the contact
	// wrote after it, the message is refused (ErrNewMessages) so nobody answers blind.
	LastSeenSeq *int64
	// Template, with Kind message, sends an approved template of the provider instead of
	// Body (spec 0020). It can be sent with the reply window closed.
	Template *domain.TemplateRequest
	// AttachmentIDs are the agent's uploads the message or note carries, in order (spec
	// 0029); with files the body may be empty.
	AttachmentIDs []uuid.UUID
	// MentionIDs are the people a note mentions (spec 0030), at most MaxMentions.
	MentionIDs []uuid.UUID
	// Email sets CC, BCC, subject and quoting of a reply in an email inbox (spec 0035).
	Email *EmailInput
	// ReplyTo is the message of the conversation this one quotes (spec 0055), nil for none.
	ReplyTo *uuid.UUID
	// Options make a message with options (spec 0062): with text alone, no files or quote.
	Options *domain.OptionsInput
	// survey: the satisfaction survey of a resolution (spec 0042), the one message that goes
	// to a resolved conversation. Only SendSurvey sets it.
	survey bool
}

func (in SendInput) validate() error {
	if domain.ValidateClientID(in.ClientMessageID) != nil {
		return domain.ErrInvalidMessage
	}
	if len(in.MentionIDs) > 0 && (in.Kind != domain.KindNote || len(in.MentionIDs) > domain.MaxMentions) {
		return domain.ErrInvalidMention
	}
	if in.Email != nil && (in.Kind != domain.KindMessage || in.Template != nil) {
		return domain.ErrEmailFieldsNotAllowed
	}
	if err := in.Email.validate(); err != nil {
		return err
	}
	if !in.Format.OrText().Valid() || (in.Template != nil && in.Format.OrText() != domain.FormatText) {
		return domain.ErrInvalidMessage
	}
	if in.Options != nil {
		return in.validateOptions()
	}
	switch {
	case in.Template != nil:
		if in.Kind != domain.KindMessage || len(in.AttachmentIDs) > 0 {
			return domain.ErrInvalidMessage
		}
		return in.Template.Validate()
	case in.Kind == domain.KindMessage || in.Kind == domain.KindNote:
		return domain.ValidateContent(in.Body, len(in.AttachmentIDs))
	}
	return domain.ErrInvalidMessage
}

// Send stores an outgoing message or internal note and queues its delivery, in one
// transaction. It is idempotent per (conversation, ClientMessageID): a retry returns the
// first message with created=false.
//
// A template is first looked up and filled at the provider, with no transaction open;
// a retry that finds its first message does not ask the provider again.
func (s *Service) Send(ctx context.Context, conversation uuid.UUID, in SendInput) (m domain.Message, created bool, err error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return m, false, err
	}
	if err := in.validate(); err != nil {
		return m, false, err
	}
	ctx = ctxTenant(ctx, a)
	body := in.Body
	if in.Template != nil {
		prev, found, err := s.sentBefore(ctx, a, conversation, in.ClientMessageID)
		switch {
		case err != nil:
			return m, false, err
		case found:
			return prev, false, nil
		}
		if body, err = s.renderTemplate(ctx, a, conversation, *in.Template); err != nil {
			return m, false, err
		}
		if domain.ValidateBody(body) != nil {
			return m, false, domain.ErrTemplateVariables
		}
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		// The row lock turns two requests with the same client id into a queue: the second
		// finds the first one's message. The unique index is the safety net.
		c, err := s.d.Repo.Lock(ctx, conversation)
		if err != nil {
			return err
		}
		if err := s.visible(ctx, a, c); err != nil {
			return err
		}
		prev, err := s.d.Messages.ByClientID(ctx, conversation, in.ClientMessageID)
		switch {
		case err == nil:
			m = prev
			return s.withFile(ctx, a.TenantID, &m)
		case !errors.Is(err, domain.ErrNotFound):
			return err
		}
		delivery := domain.DeliveryNone
		var caps *ChannelCaps
		if in.Kind == domain.KindMessage {
			cc, err := s.canAnswer(ctx, a, c, in)
			if err != nil {
				return err
			}
			caps, delivery = &cc, domain.DeliveryPending
		}
		if in.Email != nil && (caps == nil || !caps.Email) {
			return domain.ErrEmailFieldsNotAllowed
		}
		now := s.d.Clock.Now()
		seq, err := s.d.Messages.AllocateSeq(ctx, conversation, false, now)
		if err != nil {
			return err
		}
		if in.ReplyTo != nil {
			q, err := s.d.Messages.Get(ctx, *in.ReplyTo)
			if errors.Is(err, domain.ErrNotFound) || (err == nil && !domain.CanQuote(in.Kind, q, conversation)) {
				return domain.ErrReplyToNotFound
			}
			if err != nil {
				return err
			}
		}
		mentions := domain.Mentions(in.MentionIDs, a.UserID)
		if err := s.checkMentions(ctx, c, mentions); err != nil {
			return err
		}
		cid := in.ClientMessageID
		who := a.who()
		msg := domain.Message{
			ID: s.d.IDs.New(), ConversationID: conversation, Seq: seq, Direction: domain.DirectionOutgoing, Kind: in.Kind,
			Body: body, Format: in.Format.OrText(), SenderType: who.Type, SenderID: who.ID, SenderLabel: who.Label, ClientMessageID: &cid, Delivery: delivery,
			CreatedAt: now, UpdatedAt: now, MentionIDs: mentions, ReplyToID: in.ReplyTo,
		}
		if t := in.Template; t != nil {
			name, lang := t.Name, t.Language
			msg.ContentType, msg.TemplateName, msg.TemplateLanguage, msg.TemplateVariables = domain.ContentTemplate, &name, &lang, t.Variables
		}
		var subject *domain.MessageEmail
		if in.Email != nil && in.Email.Subject != nil {
			subject = &domain.MessageEmail{Subject: *in.Email.Subject}
		}
		if err := s.redactMessage(ctx, &msg, subject); err != nil {
			return err
		}
		if subject != nil {
			in.Email.Subject = &subject.Subject
		}
		m, err = s.d.Messages.Insert(ctx, msg)
		if err != nil {
			return err
		}
		if in.Options != nil {
			o, err := domain.NewOptions(*in.Options)
			if err != nil {
				return err
			}
			if err := s.d.Messages.InsertOptions(ctx, m.ID, o); err != nil {
				return err
			}
			m.Options = &o
		}
		if caps != nil && caps.Email {
			e, err := s.emailOf(ctx, conversation, in.Email, in.ReplyTo)
			if err != nil {
				return err
			}
			if err := s.d.Messages.InsertEmail(ctx, m.ID, e); err != nil {
				return err
			}
			m.Email = &e
		}
		if err := s.linkFiles(ctx, a, &m, in.AttachmentIDs, caps); err != nil {
			return err // rolls back the message and the link
		}
		created = true
		if in.Kind == domain.KindMessage {
			if err := s.d.Repo.SetLastMessage(ctx, conversation, domain.MessagePreview(plainBody(m), m.ContentType), string(domain.DirectionOutgoing), who.Type == domain.ActorUser, now); err != nil {
				return err
			}
			// Spec 0048: a person answering takes the conversation from the assistant.
			if c.AssistantSince != nil && who.Type == domain.ActorUser {
				if err := s.takeFromAssistant(ctx, a, c); err != nil {
					return err
				}
			}
			// Spec 0063: so does a person answering a conversation a flow attends.
			if c.FlowRunID != nil && who.Type == domain.ActorUser {
				if err := s.takeFromFlow(ctx, a, c); err != nil {
					return err
				}
			}
		}
		if err := s.announce(ctx, NoticeMessageCreated, c, &m); err != nil {
			return err
		}
		if in.Kind == domain.KindMessage {
			if err := s.d.Enqueuer.EnqueueDelivery(ctx, a.TenantID, m.ID); err != nil {
				return err
			}
		}
		return s.withFile(ctx, a.TenantID, &m)
	})
	return m, created, err
}

// canAnswer checks, under the row lock, that the agent may send a message to the contact
// now: the conversation is active, the contact writable, the reply policy allows them,
// they saw the last message, and on a channel with a reply window free text is sent only
// while it is open (spec 0020 §5.2).
// It returns the capabilities of the channel (none for a template or without channels).
func (s *Service) canAnswer(ctx context.Context, a Actor, c domain.Conversation, in SendInput) (ChannelCaps, error) {
	if !c.Status.Active() && (!in.survey || a.Rule == nil) {
		return ChannelCaps{}, domain.ErrConversationResolved
	}
	ok, err := s.d.Contacts.Writable(ctx, c.ContactID)
	if err != nil {
		return ChannelCaps{}, err
	}
	if !ok {
		return ChannelCaps{}, domain.ErrContactBlocked
	}
	if only, err := s.d.Inboxes.AssigneeOnly(ctx, c.InboxID); err != nil {
		return ChannelCaps{}, err
	} else if only && a.Rule == nil && a.Assistant == nil && (c.AssigneeID == nil || *c.AssigneeID != a.UserID) {
		return ChannelCaps{}, domain.ErrNotAssignee
	}
	if in.LastSeenSeq != nil && c.LastIncomingSeq > *in.LastSeenSeq {
		return ChannelCaps{}, domain.ErrNewMessages
	}
	if in.Template != nil || s.d.Channels == nil {
		return ChannelCaps{}, nil
	}
	w, caps, err := s.window(ctx, c)
	if err != nil {
		return ChannelCaps{}, err
	}
	if caps.MaxTextLength > 0 && utf8.RuneCountInString(in.Body) > caps.MaxTextLength {
		return ChannelCaps{}, domain.ErrInvalidMessage
	}
	if w.State == domain.WindowClosed || (w.HumanAgentOnly() && (a.Rule != nil || a.Assistant != nil)) {
		// Past the channel's window only a person may answer, with the human agent tag.
		return ChannelCaps{}, domain.ErrReplyWindowClosed
	}
	return caps, nil
}

// window is the reply window of the conversation now, with the capabilities of its
// channel, in the transaction of ctx.
func (s *Service) window(ctx context.Context, c domain.Conversation) (domain.ReplyWindow, ChannelCaps, error) {
	conn, provider, err := s.d.Inboxes.Channel(ctx, c.InboxID)
	if err != nil {
		return domain.ReplyWindow{}, ChannelCaps{}, err
	}
	caps := s.caps(provider)
	if caps.ReplyWindow <= 0 {
		return domain.ReplyWindow{State: domain.WindowNone}, caps, nil
	}
	_, last, err := s.d.Contacts.ReplyTarget(ctx, c.ContactID, conn)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return domain.ReplyWindow{}, ChannelCaps{}, err
	}
	now := s.d.Clock.Now()
	w := domain.WindowAt(caps.ReplyWindow, last, now)
	on, err := s.humanAgent(ctx, c.InboxID, caps)
	if err != nil || !on {
		return w, caps, err
	}
	return w.WithHumanAgent(caps.HumanAgentWindow, last, now), caps, nil
}

// humanAgent reports whether people of the inbox may answer with the human agent tag.
func (s *Service) humanAgent(ctx context.Context, inbox uuid.UUID, caps ChannelCaps) (bool, error) {
	h, ok := s.d.Inboxes.(HumanAgentInboxes)
	if !ok || caps.HumanAgentWindow <= 0 {
		return false, nil
	}
	return h.HumanAgentTag(ctx, inbox)
}

// sentBefore finds, in a short read, the message an earlier request with the same client
// id stored, after checking the person may see the conversation.
func (s *Service) sentBefore(ctx context.Context, a Actor, conversation uuid.UUID, clientID string) (m domain.Message, found bool, err error) {
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.Get(ctx, conversation)
		if err != nil {
			return err
		}
		if err := s.visible(ctx, a, c); err != nil {
			return err
		}
		m, err = s.d.Messages.ByClientID(ctx, conversation, clientID)
		switch {
		case err == nil:
			found = true
			return nil
		case errors.Is(err, domain.ErrNotFound):
			return nil
		}
		return err
	})
	return m, found, err
}

// renderTemplate finds the channel of the conversation in a short read and then, with no
// transaction open, asks the provider for the approved template and fills it.
func (s *Service) renderTemplate(ctx context.Context, a Actor, conversation uuid.UUID, t domain.TemplateRequest) (string, error) {
	var conn uuid.UUID
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.Get(ctx, conversation)
		if err != nil {
			return err
		}
		if err := s.visible(ctx, a, c); err != nil {
			return err
		}
		var provider string
		conn, provider, err = s.d.Inboxes.Channel(ctx, c.InboxID)
		if err != nil {
			return err
		}
		if !s.caps(provider).Templates {
			return domain.ErrCapabilityUnsupported
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return s.d.Channels.RenderTemplate(ctx, conn, t)
}

// Messages returns a page of the conversation, newest first. before is the seq of the last
// message already shown (0 = from the latest); more reports there are older ones.
func (s *Service) Messages(ctx context.Context, conversation uuid.UUID, before int64, limit int) (list []domain.Message, more bool, err error) {
	a, err := s.d.Auth.Read(ctx)
	if err != nil {
		return nil, false, err
	}
	if limit <= 0 || limit > domain.MaxPageSize {
		limit = 50
	}
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		c, err := s.d.Repo.Get(ctx, conversation)
		if err != nil {
			return err
		}
		if err := s.visible(ctx, a, c); err != nil {
			return err
		}
		if list, err = s.d.Messages.List(ctx, conversation, before, limit+1); err != nil {
			return err
		}
		return s.withFiles(ctx, a.TenantID, list)
	})
	if len(list) > limit {
		list, more = list[:limit], true
	}
	return list, more, err
}

// IncomingMessage is a message the contact wrote, already accepted by ingestion.
// ContentType is "" or domain.ContentText for text; for other content Body is the caption
// and may be empty.
type IncomingMessage struct {
	Inbox, Contact, Connection uuid.UUID
	ProviderMessageID, Body    string
	ContentType                string
	// Files the contact sent (spec 0029); Accept is the kinds the inbox takes.
	Files  []IncomingFile
	Accept []string
	// Location is the place the contact shared, nil otherwise.
	Location *domain.Location
	// Uploads are files a web widget visitor uploaded before sending (spec 0029), tied to
	// the message in order; Visitor is who uploaded them. The text may then be empty.
	Uploads []uuid.UUID
	Visitor uuid.UUID
	// Email is the mail side of a message of an email inbox (spec 0035), nil otherwise. An
	// automatic reply or a bounce triggers no automation rule.
	Email *domain.MessageEmail
	// ReplyToProviderID is the provider's id of the message the contact quoted (spec 0055),
	// empty for none; ReplyTo is the quoted message itself when the sender names it by omni's
	// id (a web widget visitor).
	ReplyToProviderID string
	ReplyTo           *uuid.UUID
	// Comment is where a public comment was written (spec 0061), with ContentType
	// domain.ContentComment; nil for any other message.
	Comment *domain.Comment
	// OptionPayload is the data of the option the contact picked (spec 0062), as omni gave
	// it to the provider (domain.OptionPayload); empty for a message typed by the contact.
	OptionPayload string
	// Redactions are the kinds of data the channel already hid in Body (spec 0066).
	Redactions []string
}

// RecordIncoming stores a message of the contact in its conversation (found, reopened or
// created: ADR-0029) inside the transaction of ctx. It is idempotent per provider message
// id: a replay changes nothing, not even reopening a conversation. No permission check:
// the webhook was authenticated by its token and signature.
func (s *Service) RecordIncoming(ctx context.Context, in IncomingMessage) (domain.Message, bool, error) {
	if !domain.ValidIncomingContent(in.ContentType) {
		return domain.Message{}, false, domain.ErrInvalidMessage
	}
	if in.ContentType == "" {
		in.ContentType = domain.ContentText
	}
	if in.ProviderMessageID == "" || len(in.Files) > domain.MaxFiles || len(in.Uploads) > domain.MaxFiles {
		return domain.Message{}, false, domain.ErrInvalidMessage
	}
	// A file, a place or a card without text keeps an empty body: what it holds is its content.
	if (in.ContentType == domain.ContentComment) != (in.Comment != nil) {
		return domain.Message{}, false, domain.ErrInvalidMessage
	}
	if (in.ContentType == domain.ContentText && len(in.Uploads) == 0) || in.ContentType == domain.ContentComment {
		if domain.ValidateBody(in.Body) != nil {
			return domain.Message{}, false, domain.ErrInvalidMessage
		}
	} else if utf8.RuneCountInString(in.Body) > domain.MaxBodyLen {
		return domain.Message{}, false, domain.ErrInvalidMessage
	}
	if strings.TrimSpace(in.Body) == "" {
		in.Body = ""
	}
	// Spec 0066: what the channel hid already comes in Redactions; a widget visitor's text is
	// hidden here.
	kinds, err := s.redact(ctx, &in.Body, in.Email)
	if err != nil {
		return domain.Message{}, false, err
	}
	in.Redactions = mergeKinds(in.Redactions, kinds)
	if prev, err := s.d.Messages.ByProviderID(ctx, in.Connection, in.ProviderMessageID); err == nil {
		if prev.ContentType != domain.ContentUnsupported || in.ContentType == domain.ContentUnsupported {
			if tenant, ok := ptenancy.TenantID(ctx); ok {
				err = s.withFile(ctx, tenant, &prev)
			}
			return prev, false, err
		}
		// The provider resent as real content a message it first gave as unsupported.
		m, ok, err := s.d.Messages.ReplaceUnsupported(ctx, prev.ID, in.Body, in.ContentType, in.Location, s.d.Clock.Now())
		if err != nil || !ok {
			return prev, false, err
		}
		if err := s.recordFiles(ctx, m, in); err != nil {
			return m, false, err
		}
		return m, false, s.announceMessage(ctx, NoticeMessageUpdated, m)
	} else if !errors.Is(err, domain.ErrNotFound) {
		return domain.Message{}, false, err
	}
	if (in.Email != nil && (in.Email.AutoReply || in.Email.Bounce)) || in.Comment != nil {
		// A public comment triggers no rule either: rules answer direct messages (spec 0061 §5).
		ctx = withoutAutomation(ctx)
	}
	o, err := s.FindOrCreate(ctx, in.Inbox, in.Contact, domain.ActorContact, nil)
	if err != nil {
		return domain.Message{}, false, err
	}
	now := s.d.Clock.Now()
	seq, err := s.d.Messages.AllocateSeq(ctx, o.Conversation.ID, true, now)
	if err != nil {
		return domain.Message{}, false, err
	}
	replyTo, replyRef, err := s.incomingQuote(ctx, o.Conversation.ID, in)
	if err != nil {
		return domain.Message{}, false, err
	}
	chosen, optionsMsg, tapped, err := s.chosenOption(ctx, o.Conversation.ID, in, now)
	if err != nil {
		return domain.Message{}, false, err
	}
	if optionsMsg != nil {
		// The answer quotes the message with the options (spec 0062 §5).
		replyTo = optionsMsg
	}
	cid, pid := in.Contact, in.ProviderMessageID
	conn := in.Connection
	m, err := s.d.Messages.Insert(ctx, domain.Message{
		ID: s.d.IDs.New(), ConversationID: o.Conversation.ID, Seq: seq, Direction: domain.DirectionIncoming,
		Kind: domain.KindMessage, Body: in.Body, Format: domain.FormatText, SenderType: domain.ActorContact, SenderID: &cid,
		ConnectionID: &conn, ProviderMessageID: &pid, Delivery: domain.DeliveryNone, ContentType: in.ContentType,
		Location: in.Location, CreatedAt: now, UpdatedAt: now, ReplyToID: replyTo, ReplyToProviderID: replyRef,
		ChosenOption: chosen, Redactions: in.Redactions,
	})
	if err != nil {
		return domain.Message{}, false, err
	}
	if in.Email != nil {
		if err := s.d.Messages.InsertEmail(ctx, m.ID, *in.Email); err != nil {
			return domain.Message{}, false, err
		}
		e := *in.Email
		e.HasHTML, e.HTML = e.HTML != "", ""
		m.Email = &e
	}
	if in.Comment != nil {
		c := domain.Comment{PostRef: in.Comment.PostRef, PostURL: in.Comment.PostURL, ParentRef: in.Comment.ParentRef}
		if err := s.d.Messages.InsertComment(ctx, m.ID, c); err != nil {
			return domain.Message{}, false, err
		}
		m.Comment = &c
	}
	if chosen != nil {
		if err := s.recordChosen(ctx, *optionsMsg, *chosen, now, tapped); err != nil {
			return domain.Message{}, false, err
		}
	}
	if err := s.recordFiles(ctx, m, in); err != nil {
		return domain.Message{}, false, err
	}
	if err := s.linkUploads(ctx, &m, in); err != nil {
		return domain.Message{}, false, err
	}
	if err := s.d.Repo.SetLastMessage(ctx, o.Conversation.ID, domain.MessagePreview(m.Body, m.ContentType), string(domain.DirectionIncoming), false, now); err != nil {
		return domain.Message{}, false, err
	}
	if m.ReplyToID != nil || m.ReplyToProviderID != nil {
		list := []domain.Message{m}
		if err := s.withQuotes(ctx, list); err != nil {
			return domain.Message{}, false, err
		}
		m = list[0]
	}
	return m, true, s.announce(ctx, NoticeMessageCreated, o.Conversation, &m)
}

// incomingQuote resolves what a message of the contact quotes (spec 0055 §4): the quoted
// message when it is in the conversation, and the provider's id of it. A quote of a note
// or of another conversation is dropped: the contact cannot have seen it.
func (s *Service) incomingQuote(ctx context.Context, conversation uuid.UUID, in IncomingMessage) (*uuid.UUID, *string, error) {
	if in.ReplyTo != nil {
		q, err := s.d.Messages.Get(ctx, *in.ReplyTo)
		switch {
		case errors.Is(err, domain.ErrNotFound):
			return nil, nil, nil
		case err != nil:
			return nil, nil, err
		case !domain.CanQuote(domain.KindMessage, q, conversation):
			return nil, nil, nil
		}
		id := q.ID
		return &id, nil, nil
	}
	ref := in.ReplyToProviderID
	if ref == "" || len(ref) > domain.MaxProviderIDLen {
		return nil, nil, nil
	}
	q, err := s.d.Messages.ByProviderID(ctx, in.Connection, ref)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return nil, &ref, nil
	case err != nil:
		return nil, nil, err
	case !domain.CanQuote(domain.KindMessage, q, conversation):
		return nil, &ref, nil
	}
	// Both are kept: the quote still says what it was if the quoted message is deleted.
	id := q.ID
	return &id, &ref, nil
}

// DeliveryReport is a delivery state a provider reported for a message omni sent.
type DeliveryReport struct {
	State domain.Delivery
	// Code is the provider's failure code (failed only).
	Code string
	// PricingCategory and Billable are what the provider says the message costs, if it said.
	PricingCategory string
	Billable        *bool
}

// ApplyDelivery records a delivery state the provider reported for a message omni sent.
// States only move forward; a late or repeated one is ignored (false). A message omni has
// no record of sending is domain.ErrUnknownProviderMessage: its send may not have stored
// the provider id yet, so the caller may try again later.
func (s *Service) ApplyDelivery(ctx context.Context, connection uuid.UUID, providerMessageID string, r DeliveryReport) (bool, error) {
	switch r.State {
	case domain.DeliverySent, domain.DeliveryDelivered, domain.DeliveryRead, domain.DeliveryFailed:
	default:
		return false, nil
	}
	if len(r.Code) > domain.MaxFailureCodeLen {
		r.Code = ""
	}
	now := s.d.Clock.Now()
	ok, err := s.d.Messages.Advance(ctx, connection, providerMessageID, r.State, r.Code, now)
	if err != nil {
		return false, err
	}
	m, err := s.d.Messages.ByProviderID(ctx, connection, providerMessageID)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return false, domain.ErrUnknownProviderMessage
	case err != nil:
		return ok, err
	case m.Direction != domain.DirectionOutgoing:
		return false, nil
	}
	if r.PricingCategory != "" || r.Billable != nil {
		if err := s.d.Messages.SetPricing(ctx, connection, providerMessageID, r.PricingCategory, r.Billable, now); err != nil {
			return ok, err
		}
	}
	if !ok {
		return false, nil
	}
	return true, s.announceMessage(ctx, NoticeMessageUpdated, m)
}

// UpToLookback bounds how far back a report up to a time reaches (spec 0081 §5): older
// messages were already reported or will never be.
const UpToLookback = 30 * 24 * time.Hour

// ApplyDeliveryUpTo records that the contact received or read everything omni sent them on
// the connection up to upTo (Messenger reports reads that way, spec 0081). Only delivered
// and read count; states only move forward. It returns how many messages changed.
func (s *Service) ApplyDeliveryUpTo(ctx context.Context, connection, contact uuid.UUID, state domain.Delivery, upTo time.Time) (int, error) {
	if state != domain.DeliveryDelivered && state != domain.DeliveryRead {
		return 0, nil
	}
	now := s.d.Clock.Now()
	if upTo.After(now) {
		// A clock ahead of ours cannot mark what omni sends after now.
		upTo = now
	}
	ids, err := s.d.Messages.AdvanceUpTo(ctx, connection, contact, state, upTo.Add(-UpToLookback), upTo, now)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		m, err := s.d.Messages.Get(ctx, id)
		if err != nil {
			return 0, err
		}
		if err := s.announceMessage(ctx, NoticeMessageUpdated, m); err != nil {
			return 0, err
		}
	}
	return len(ids), nil
}

// Deliver sends one queued message to its provider. The network call happens outside any
// transaction. It is idempotent: a message that is no longer pending is left alone. A
// permanent failure marks the message failed; any other error is returned so River retries.
func (s *Service) Deliver(ctx context.Context, tenantID, messageID uuid.UUID) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenantID {
		return domain.ErrJobTenantMismatch
	}
	var req DeliveryRequest
	skip, noTarget := false, false
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		m, err := s.d.Messages.Get(ctx, messageID)
		if errors.Is(err, domain.ErrNotFound) || (err == nil && m.Delivery != domain.DeliveryPending) {
			skip = true
			return nil
		} else if err != nil {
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
		req = DeliveryRequest{ConnectionID: conn, Provider: provider, ContactID: c.ContactID, MessageID: m.ID, Body: m.Body, Format: m.Format.OrText()}
		ref, last, err := s.d.Contacts.ReplyTarget(ctx, c.ContactID, conn)
		switch {
		case errors.Is(err, domain.ErrNotFound):
			noTarget = true
		case err != nil:
			return err
		}
		req.ContactRef = ref
		if req.Comment, err = s.commentDelivery(ctx, m); err != nil {
			return err
		}
		if req.Comment != nil {
			// An answer to a comment goes to the comment: no window, quote or files.
			noTarget = false
			return nil
		}
		if s.d.Channels != nil && m.SenderType == domain.ActorUser {
			caps := s.caps(provider)
			if w := domain.WindowAt(caps.ReplyWindow, last, s.d.Clock.Now()); w.State == domain.WindowClosed {
				if req.HumanAgent, err = s.humanAgent(ctx, c.InboxID, caps); err != nil {
					return err
				}
			}
		}
		if m.ReplyToID != nil {
			// The channel shows the quote only when the quoted message has its id there.
			q, err := s.d.Messages.Get(ctx, *m.ReplyToID)
			switch {
			case errors.Is(err, domain.ErrNotFound):
			case err != nil:
				return err
			case q.ProviderMessageID != nil && q.ConnectionID != nil && *q.ConnectionID == conn:
				req.ReplyToRef = *q.ProviderMessageID
			}
		}
		if m.ContentType == domain.ContentTemplate && m.TemplateName != nil && m.TemplateLanguage != nil {
			req.Template = &TemplateRef{Name: *m.TemplateName, Language: *m.TemplateLanguage, Variables: m.TemplateVariables}
		}
		if req.Template == nil {
			if req.Options, req.Body, err = s.optionsDelivery(ctx, m, s.caps(provider)); err != nil {
				return err
			}
		}
		if s.d.Files != nil && req.Template == nil {
			byMessage, err := s.d.Files.ForMessages(ctx, tenantID, []uuid.UUID{m.ID})
			if err != nil {
				return err
			}
			req.Files = byMessage[m.ID]
		}
		if req.Email, err = s.deliveryEmail(ctx, c.InboxID, m); err != nil {
			return err
		}
		return nil
	})
	if err != nil || skip {
		return err
	}
	if noTarget {
		// The contact has no identity on the inbox's connection (a contact created by hand
		// in another inbox): nothing to send to, ever.
		return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
			if err := s.d.Messages.MarkFailed(ctx, messageID, "no_recipient", s.d.Clock.Now()); err != nil {
				return err
			}
			return s.announceStored(ctx, messageID)
		})
	}
	var providerID, recipient string
	var derr error
	if req.Comment != nil {
		providerID, recipient, derr = s.deliverComment(ctx, req) // network: no transaction open
	} else {
		providerID, derr = s.d.Deliverer.Deliver(ctx, req) // network: no transaction open
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		now := s.d.Clock.Now()
		switch {
		case derr == nil:
			if err := s.d.Messages.MarkDispatched(ctx, messageID, req.ConnectionID, providerID, now); err != nil {
				return err
			}
			if l, ok := s.d.Contacts.(IdentityLinker); ok && recipient != "" {
				// The author of a comment answered by private message is reached at this id
				// in direct messages; their answer finds the same contact (spec 0061 §5).
				if err := l.LinkIdentity(ctx, req.ContactID, req.ConnectionID, recipient); err != nil {
					return err
				}
			}
			return s.announceStored(ctx, messageID)
		case errors.Is(derr, domain.ErrDeliveryUnknown):
			if err := s.d.Messages.MarkUnknown(ctx, messageID, now); err != nil {
				return err
			}
			return s.announceStored(ctx, messageID)
		case errors.Is(derr, domain.ErrPermanentDelivery):
			code := "rejected"
			var pe *domain.PermanentError
			if errors.As(derr, &pe) && pe.Code != "" && len(pe.Code) <= domain.MaxFailureCodeLen {
				code = pe.Code
			}
			if err := s.d.Messages.MarkFailed(ctx, messageID, code, now); err != nil {
				return err
			}
			return s.announceStored(ctx, messageID)
		}
		return fmt.Errorf("conversations: deliver: %w", derr)
	})
}

// deliverComment sends an answer to a comment through a deliverer that answers comments.
func (s *Service) deliverComment(ctx context.Context, req DeliveryRequest) (string, string, error) {
	cd, ok := s.d.Deliverer.(CommentDeliverer)
	if !ok || req.Comment.Ref == "" {
		return "", "", &domain.PermanentError{Code: "comment_unavailable"}
	}
	return cd.DeliverComment(ctx, req)
}

// GiveUp marks the message failed once River stops retrying it.
func (s *Service) GiveUp(ctx context.Context, tenantID, messageID uuid.UUID) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenantID {
		return domain.ErrJobTenantMismatch
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.d.Messages.MarkFailed(ctx, messageID, "retries_exhausted", s.d.Clock.Now()); err != nil {
			return err
		}
		return s.announceStored(ctx, messageID)
	})
}

// announceStored announces the current state of a stored message (its delivery changed).
func (s *Service) announceStored(ctx context.Context, id uuid.UUID) error {
	m, err := s.d.Messages.Get(ctx, id)
	if err != nil {
		return err
	}
	return s.announceMessage(ctx, NoticeMessageUpdated, m)
}

// plainBody is the text of m without the marks of its format (spec 0039), for the previews
// of the list and the notices.
func plainBody(m domain.Message) string {
	if m.Format == domain.FormatMarkdown {
		return richtext.Plain(m.Body)
	}
	return m.Body
}
