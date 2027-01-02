package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/attachments"
	"github.com/Olmedo1996/omni/internal/modules/calls"
	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/email"
	"github.com/Olmedo1996/omni/internal/modules/channels/meta/metajobs"
	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/modules/inboxes"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/modules/realtime"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// channelResolver answers the channels module which connection a webhook token is and its
// credentials. channels does not import integrations' internals; this adapter is the only
// place that knows both.
type channelResolver struct{ integrations *integrations.Module }

var _ channels.Resolver = channelResolver{}

func (r channelResolver) ResolveWebhookSecrets(ctx context.Context, token string) (channels.Connection, map[string]string, error) {
	c, creds, err := r.integrations.ResolveWebhookSecrets(ctx, token)
	if err != nil {
		if errors.Is(err, integrations.ErrNotFound) {
			return channels.Connection{}, nil, channels.ErrUnknownWebhook
		}
		return channels.Connection{}, nil, err
	}
	return channels.Connection{
		ID: c.ID, TenantID: c.TenantID, Provider: c.Provider, ExternalID: c.ExternalID, ViaPreviousToken: c.ViaPreviousToken,
	}, creds, nil
}

// channelInboxes answers channels which connection feeds an inbox (diagnostics, spec 0017).
// It runs in the transaction of ctx, so an inbox of another company is simply not found.
type channelInboxes struct{ inboxes *inboxes.Module }

var _ channels.Inboxes = channelInboxes{}

func (c channelInboxes) ConnectionOf(ctx context.Context, inbox uuid.UUID) (uuid.UUID, error) {
	in, err := c.inboxes.Get(ctx, inbox)
	if err != nil {
		if errors.Is(err, inboxes.ErrNotFound) {
			return uuid.Nil, channels.ErrInboxNotFound
		}
		return uuid.Nil, err
	}
	return in.ConnectionID, nil
}

// channelContacts lets channels resolve the contact of a sender without importing contacts'
// internals. It runs in the transaction of ctx.
type channelContacts struct{ contacts *contacts.Module }

var _ channels.Contacts = channelContacts{}

func (c channelContacts) ResolveByIdentity(ctx context.Context, in channels.ResolveInput) (channels.Resolved, error) {
	res, err := c.contacts.ResolveByIdentity(ctx, contacts.ResolveInput{
		ConnectionID: in.ConnectionID, ExternalID: in.ExternalID, ProfileName: in.ProfileName,
		MatchPhone: in.MatchPhone, PhoneProved: in.PhoneProved, MatchEmail: in.MatchEmail, InboundAt: in.InboundAt,
	})
	if err != nil {
		return channels.Resolved{}, err
	}
	return channels.Resolved{ContactID: res.Contact.ID, Blocked: res.Blocked}, nil
}

// conversationInboxes answers the conversations module what it needs of inboxes. It runs in
// the transaction of ctx.
type conversationInboxes struct {
	inboxes      *inboxes.Module
	integrations *integrations.Module
	identity     *identity.Module // spec 0035: the agent's name on an email reply; nil names none
}

var (
	_ conversations.Inboxes      = conversationInboxes{}
	_ conversations.EmailSenders = conversationInboxes{}
)

// EmailSender is the From name of an email reply (spec 0035 §5): "Ana de Empresa" in the
// friendly style, the business name (or the inbox name) in the professional one or for an
// automation. The quote line follows the agent's language.
func (c conversationInboxes) EmailSender(ctx context.Context, inbox uuid.UUID, agent *uuid.UUID) (conversations.EmailSender, error) {
	in, err := c.inboxes.Get(ctx, inbox)
	if err != nil {
		return conversations.EmailSender{}, err
	}
	company := in.Name
	if in.BusinessName != nil && strings.TrimSpace(*in.BusinessName) != "" {
		company = *in.BusinessName
	}
	name, locale := "", "es"
	if agent != nil && c.identity != nil {
		users, err := c.identity.UsersByIDsTx(ctx, []uuid.UUID{*agent})
		if err != nil {
			return conversations.EmailSender{}, err
		}
		if u, ok := users[*agent]; ok {
			name = u.DisplayName
			if u.Locale != "" {
				locale = u.Locale
			}
		}
	}
	return conversations.EmailSender{
		Name: email.SenderName(in.SenderNameStyle == inboxes.StyleFriendly, name, company, locale), Locale: locale,
	}, nil
}

func (c conversationInboxes) ReopenWindowDays(ctx context.Context, inbox uuid.UUID) (int, error) {
	p, err := c.inboxes.Policy(ctx, inbox)
	if err != nil {
		return 0, err
	}
	return p.ReopenWindowDays, nil
}

func (c conversationInboxes) VisibleIDs(ctx context.Context, user uuid.UUID, admin bool) ([]uuid.UUID, error) {
	return c.inboxes.VisibleIDs(ctx, user, admin)
}

func (c conversationInboxes) IsMember(ctx context.Context, inbox, user uuid.UUID) (bool, error) {
	return c.inboxes.IsMember(ctx, inbox, user)
}

func (c conversationInboxes) AssigneeOnly(ctx context.Context, inbox uuid.UUID) (bool, error) {
	p, err := c.inboxes.Policy(ctx, inbox)
	if err != nil {
		return false, err
	}
	return p.ReplyPolicy == inboxes.ReplyAssigneeOnly, nil
}

// HumanAgentTag implements conversations.HumanAgentInboxes (spec 0051 §5.2).
func (c conversationInboxes) HumanAgentTag(ctx context.Context, inbox uuid.UUID) (bool, error) {
	in, err := c.inboxes.Get(ctx, inbox)
	if err != nil {
		return false, err
	}
	return in.HumanAgentTag, nil
}

func (c conversationInboxes) Channel(ctx context.Context, inbox uuid.UUID) (uuid.UUID, string, error) {
	in, err := c.inboxes.Get(ctx, inbox)
	if err != nil {
		return uuid.Nil, "", err
	}
	conn, err := c.integrations.Get(ctx, in.ConnectionID)
	if err != nil {
		return uuid.Nil, "", err
	}
	return in.ConnectionID, conn.Provider, nil
}

// conversationContacts answers whether an agent may write to a contact.
type conversationContacts struct {
	contacts *contacts.Module
	// integrations tells the provider of a connection, for a WhatsApp contact known only by
	// its phone (spec 0059); nil knows none.
	integrations *integrations.Module
}

var _ conversations.Contacts = conversationContacts{}

func (c conversationContacts) Writable(ctx context.Context, contact uuid.UUID) (bool, error) {
	ct, err := c.contacts.Get(ctx, contact)
	switch {
	case errors.Is(err, contacts.ErrNotFound):
		return false, conversations.ErrNotFound
	case err != nil:
		return false, err
	}
	return ct.BlockedAt == nil && ct.DeletedAt == nil && ct.ErasedAt == nil, nil
}

var _ conversations.IdentityLinker = conversationContacts{}

// LinkIdentity gives the contact the identity a private reply reached (spec 0061); one that
// belongs to another contact stays theirs. An id that is not valid is ignored.
func (c conversationContacts) LinkIdentity(ctx context.Context, contact, connection uuid.UUID, ref string) error {
	_, err := c.contacts.LinkIdentity(ctx, contact, connection, ref)
	if errors.Is(err, contacts.ErrInvalidExternalID) {
		return nil
	}
	return err
}

// ReplyTarget is the identity a reply goes to: the one the contact wrote from last on the
// connection (spec 0020 §5.4), with when it last wrote.
func (c conversationContacts) ReplyTarget(ctx context.Context, contact, connection uuid.UUID) (string, *time.Time, error) {
	id, err := c.contacts.ReplyIdentity(ctx, contact, connection)
	switch {
	case errors.Is(err, contacts.ErrNotFound):
		// Spec 0059: a contact imported with a phone who never wrote on WhatsApp is reached
		// at that phone; the reply window is closed, so only a template goes. One imported
		// with an email address who never wrote to the mailbox is reached at that address.
		if to, ok := c.phoneTarget(ctx, contact, connection); ok {
			return to, nil, nil
		}
		return "", nil, conversations.ErrNotFound
	case err != nil:
		return "", nil, err
	}
	return id.ExternalID, id.LastInboundAt, nil
}

// phoneTarget is the WhatsApp id of a contact's phone (its digits, no "+") when the
// connection is a WhatsApp one, or the contact's email address when it is a mailbox.
func (c conversationContacts) phoneTarget(ctx context.Context, contact, connection uuid.UUID) (string, bool) {
	if c.integrations == nil {
		return "", false
	}
	conn, err := c.integrations.Get(ctx, connection)
	if err != nil || (conn.Provider != "whatsapp" && conn.Provider != "email") {
		return "", false
	}
	ct, err := c.contacts.Get(ctx, contact)
	if err != nil {
		return "", false
	}
	if conn.Provider == "email" {
		if ct.Email == nil || strings.TrimSpace(*ct.Email) == "" {
			return "", false
		}
		return strings.ToLower(strings.TrimSpace(*ct.Email)), true
	}
	if ct.Phone == nil {
		return "", false
	}
	digits := strings.TrimPrefix(*ct.Phone, "+")
	if digits == "" || strings.Trim(digits, "0123456789") != "" {
		return "", false
	}
	return digits, true
}

// conversationSink turns an accepted inbound event into its effect (spec 0012): a message
// of the contact is stored in its conversation (found, reopened or created, spec 0011), a
// delivery state moves the matching outgoing message forward. It runs in the transaction of
// the receipt, so the effect and its proof commit together.
type conversationSink struct {
	conversations *conversations.Module
	inboxes       *inboxes.Module
	attachments   *attachments.Module // spec 0029; nil knows no sent files
	// Spec 0051: a Messenger or Instagram message brings no name; its contact's profile is
	// read later by a job. Nil queues none.
	integrations *integrations.Module
	metaJobs     metajobs.Inserter
	// Spec 0069: the calls of WhatsApp inboxes; nil drops call notices.
	calls *calls.Module
}

var _ channels.Sink = conversationSink{}

func (s conversationSink) Accept(ctx context.Context, a channels.Accepted) error {
	switch a.Event.Kind {
	case channels.KindCall:
		return s.acceptCall(ctx, a)
	case channels.KindEcho:
		return s.acceptEcho(ctx, a)
	case channels.KindMessage:
		if a.Event.ContentType == channels.ContentDeleted {
			// The contact deleted it at the provider (spec 0051 §5.3).
			return s.conversations.MarkDeleted(ctx, a.ConnectionID, a.Event.MessageID)
		}
		inbox, err := s.inboxes.ByConnection(ctx, a.ConnectionID)
		if err != nil {
			return err
		}
		providerID := a.Event.MessageID
		if providerID == "" {
			providerID = a.Event.EventID
		}
		in := conversations.IncomingMessage{
			Inbox: inbox.ID, Contact: a.ContactID, Connection: a.ConnectionID,
			ProviderMessageID: providerID, Body: a.Event.Text, ContentType: a.Event.ContentType,
			Accept: inbox.IncomingFileKinds, ReplyToProviderID: a.Event.ReplyTo, OptionPayload: a.Event.OptionRef,
			Redactions: a.Event.Redacted,
		}
		for _, m := range a.Event.Media {
			in.Files = append(in.Files, conversations.IncomingFile{
				Ref: m.Ref, Filename: m.Filename, ContentType: m.MimeType, Class: m.Class, Size: m.Size,
			})
		}
		if l := a.Event.Location; l != nil {
			in.Location = &conversations.Location{Latitude: l.Latitude, Longitude: l.Longitude, Name: l.Name, Address: l.Address}
		}
		if c := a.Event.Comment; c != nil && a.Event.ContentType == channels.ContentComment {
			in.Comment = &conversations.Comment{PostRef: c.PostRef, PostURL: c.PostURL, ParentRef: c.ParentRef}
		}
		if e := a.Event.Email; e != nil {
			in.Email = &conversations.MessageEmail{
				Subject: e.Subject, FromAddress: e.From, FromName: e.FromName, To: e.To, Cc: e.Cc,
				HeaderMessageID: e.HeaderMessageID, InReplyTo: e.InReplyTo, References: e.References, SentAt: e.SentAt,
				AutoReply: e.AutoReply, Bounce: e.Bounce, HTML: e.HTML, HasHTML: e.HTML != "", HasRemoteImages: e.HasRemoteImages,
			}
		}
		_, _, err = s.conversations.RecordIncoming(ctx, in)
		if errors.Is(err, conversations.ErrInvalidMessage) {
			return nil // an empty or oversized text is dropped, not retried for a day
		}
		if err != nil {
			return err
		}
		return s.queueProfile(ctx, a)
	case channels.KindStatus:
		if a.Event.UpTo {
			// Everything sent to the contact up to a time (Messenger, spec 0081).
			_, err := s.conversations.ApplyDeliveryUpTo(ctx, a.ConnectionID, a.ContactID, conversations.Delivery(a.Event.Status), a.Event.OccurredAt)
			return err
		}
		_, err := s.conversations.ApplyDelivery(ctx, a.ConnectionID, a.Event.MessageID, conversations.DeliveryReport{
			State: conversations.Delivery(a.Event.Status), Code: a.Event.FailureCode,
			PricingCategory: a.Event.PricingCategory, Billable: a.Event.Billable,
		})
		if errors.Is(err, conversations.ErrUnknownProviderMessage) {
			// The status of the company's reaction (spec 0045): WhatsApp reports one it
			// could not deliver as a failed status of the reaction's own id.
			rerr := s.conversations.ApplyReactionDelivery(ctx, a.ConnectionID, a.Event.MessageID, conversations.DeliveryReport{
				State: conversations.Delivery(a.Event.Status), Code: a.Event.FailureCode,
			})
			if !errors.Is(rerr, conversations.ErrUnknownReaction) {
				return rerr
			}
			if sent, serr := s.sentFile(ctx, a.Event.MessageID); serr != nil || sent {
				// A file after the first of a message: its state is the first file's.
				return serr
			}
			// The webhook came before the send stored the provider id: try again later.
			return channels.ErrNotYet
		}
		return err
	case channels.KindEdit:
		// The contact changed a message (spec 0055 §5); one omni does not have is dropped.
		return s.conversations.ApplyIncomingEdit(ctx, a.ConnectionID, a.Event.MessageID, a.Event.Text, a.Event.Redacted)
	case channels.KindReaction:
		// A reaction to a message omni does not have is dropped (spec 0045 §4).
		_, err := s.conversations.ContactReact(ctx, a.ConnectionID, a.ContactID, a.Event.MessageID, a.Event.Text, a.Event.OccurredAt)
		return err
	}
	return nil
}

// TakesComments implements channels.CommentFilter: an inbox takes the public comments of
// the posts only when an administrator turned them on (spec 0061). A connection without an
// inbox takes none.
func (s conversationSink) TakesComments(ctx context.Context, connection uuid.UUID) (bool, error) {
	in, err := s.inboxes.ByConnection(ctx, connection)
	if errors.Is(err, inboxes.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return in.CommentsEnabled && !in.Archived(), nil
}

// acceptEcho stores what the company sent from the provider's own app (spec 0051 §5.4).
// The copy of a message omni sent changes nothing; an echo that names no message of omni
// waits EchoWait for omni's send to store the provider id before it is taken as written
// outside omni.
func (s conversationSink) acceptEcho(ctx context.Context, a channels.Accepted) error {
	own, err := s.conversations.IsOwnEcho(ctx, a.ConnectionID, a.Event.MessageID, a.Event.EchoOf)
	if err != nil {
		return err
	}
	if !own {
		if own, err = s.sentFile(ctx, a.Event.MessageID); err != nil {
			return err
		}
	}
	if own {
		return channels.ErrOwnEcho
	}
	if a.Age < channels.EchoWait {
		return channels.ErrNotYet
	}
	inbox, err := s.inboxes.ByConnection(ctx, a.ConnectionID)
	if err != nil {
		return err
	}
	in := conversations.EchoMessage{
		Inbox: inbox.ID, Contact: a.ContactID, Connection: a.ConnectionID, ProviderMessageID: a.Event.MessageID,
		Body: a.Event.Text, ContentType: a.Event.ContentType, Accept: inbox.IncomingFileKinds,
		Redactions: a.Event.Redacted,
	}
	for _, m := range a.Event.Media {
		in.Files = append(in.Files, conversations.IncomingFile{
			Ref: m.Ref, Filename: m.Filename, ContentType: m.MimeType, Class: m.Class, Size: m.Size,
		})
	}
	_, _, err = s.conversations.RecordEcho(ctx, in)
	if errors.Is(err, conversations.ErrInvalidMessage) {
		return nil
	}
	return err
}

// queueProfile queues the reading of the contact's name when the provider sent none and
// the channel is Messenger or Instagram (spec 0051 §4), in the receipt's transaction.
func (s conversationSink) queueProfile(ctx context.Context, a channels.Accepted) error {
	if s.metaJobs == nil || s.integrations == nil || a.Event.ContactName != "" {
		return nil
	}
	conn, err := s.integrations.Get(ctx, a.ConnectionID)
	if err != nil || !isMeta(conn.Provider) {
		return err
	}
	return metajobs.Queue(ctx, s.metaJobs, a.ConnectionID, a.Event.ContactRef)
}

// sentFile reports whether the provider id is of a file sent with a message (spec 0029).
func (s conversationSink) sentFile(ctx context.Context, providerID string) (bool, error) {
	if s.attachments == nil {
		return false, nil
	}
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return false, ptenancy.ErrNoTenant
	}
	return s.attachments.IsSentFile(ctx, tenant, providerID)
}

// providerDeliverer routes a delivery to the outbound adapter of its provider (spec 0020
// §5.4). A provider without one is a permanent failure, never a silent drop.
type providerDeliverer map[string]conversations.Deliverer

var _ conversations.Deliverer = providerDeliverer{}

func (d providerDeliverer) Deliver(ctx context.Context, r conversations.DeliveryRequest) (string, error) {
	dl, ok := d[r.Provider]
	if !ok {
		return "", fmt.Errorf("provider %q cannot send: %w", r.Provider, &conversations.PermanentError{Code: "provider_unavailable"})
	}
	return dl.Deliver(ctx, r)
}

var (
	_ conversations.CommentDeliverer = providerDeliverer{}
	_ conversations.CommentModerator = providerDeliverer{}
)

// DeliverComment routes an answer to a comment (spec 0061) to a provider that answers them.
func (d providerDeliverer) DeliverComment(ctx context.Context, r conversations.DeliveryRequest) (string, string, error) {
	dl, ok := d[r.Provider].(conversations.CommentDeliverer)
	if !ok {
		return "", "", &conversations.PermanentError{Code: "comment_unavailable"}
	}
	return dl.DeliverComment(ctx, r)
}

// HideComment routes hiding or showing a comment to a provider that can.
func (d providerDeliverer) HideComment(ctx context.Context, connection uuid.UUID, provider, ref string, hidden bool) error {
	m, ok := d[provider].(conversations.CommentModerator)
	if !ok {
		return &conversations.PermanentError{Code: "comment_unavailable"}
	}
	return m.HideComment(ctx, connection, provider, ref, hidden)
}

// simulatorDeliverer is the outbound side of the simulator provider: it accepts every
// message and answers with a provider id.
type simulatorDeliverer struct{}

var _ conversations.Deliverer = simulatorDeliverer{}

func (simulatorDeliverer) Deliver(_ context.Context, r conversations.DeliveryRequest) (string, error) {
	return "sim_" + r.MessageID.String(), nil
}

// conversationPublisher turns the announcements of conversations into realtime events,
// in the transaction of ctx (spec 0013). The company comes from ctx, never from the caller.
type conversationPublisher struct{}

var _ conversations.Publisher = conversationPublisher{}

func (conversationPublisher) Publish(ctx context.Context, n conversations.Notice) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	e := realtime.Event{
		Type: n.Type, TenantID: tenant, InboxID: n.InboxID, ConversationID: n.ConversationID,
		MessageID: n.MessageID, Seq: n.Seq, ContactID: n.ContactID, Internal: n.Internal,
	}
	if n.Type == conversations.NoticeConversationTyping {
		e.Actor, e.Typing = realtime.ActorAgent, n.Typing
	}
	return realtime.Publish(ctx, e)
}

// realtimeAccess says what a connected person may see: their role in the company and the
// inboxes it gives them.
type realtimeAccess struct {
	tenancy *tenancy.Module
	inboxes *inboxes.Module
}

var _ realtime.Access = realtimeAccess{}

func (a realtimeAccess) Resolve(ctx context.Context, user uuid.UUID) (realtime.Grant, error) {
	roles, err := a.tenancy.RolesByUsersTx(ctx, []uuid.UUID{user})
	if err != nil {
		return realtime.Grant{}, err
	}
	role, ok := roles[user]
	if !ok {
		return realtime.Grant{}, realtime.ErrForbidden
	}
	admin := role == tenancy.RoleAdmin
	ids, err := a.inboxes.VisibleIDs(ctx, user, admin)
	if err != nil {
		return realtime.Grant{}, err
	}
	return realtime.Grant{Admin: admin, Inboxes: ids}, nil
}

// acceptCall applies a call notice of WhatsApp (spec 0069) in the transaction of the receipt.
func (s conversationSink) acceptCall(ctx context.Context, a channels.Accepted) error {
	c := a.Event.Call
	if s.calls == nil || c == nil {
		return nil
	}
	inbox, err := s.inboxes.ByConnection(ctx, a.ConnectionID)
	if err != nil {
		return err
	}
	at := a.Event.OccurredAt
	if c.EndedAt != nil {
		at = *c.EndedAt
	} else if c.StartedAt != nil {
		at = *c.StartedAt
	}
	err = s.calls.HandleEvent(ctx, calls.Event{
		Inbox: inbox.ID, Contact: a.ContactID, CallID: c.CallID, Kind: c.Event, Direction: c.Direction,
		SDP: c.SDP, Status: c.Status, Duration: c.Duration, ErrorCode: c.ErrorCode, At: at,
		Permanent: c.Permanent, ExpiresAt: c.ExpiresAt,
	})
	if errors.Is(err, calls.ErrNotYet) {
		return channels.ErrNotYet // the answer to a call omni is still recording
	}
	return err
}
