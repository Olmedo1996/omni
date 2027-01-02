package webchat

import (
	"context"
	"errors"
	"strings"

	"github.com/Olmedo1996/omni/internal/platform/richtext"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/assignments"
	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/modules/inboxes"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/modules/realtime"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/modules/webchat/app"
	"github.com/Olmedo1996/omni/internal/modules/webchat/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// The adapters below are the ports of app over the other modules' public packages.

type connectionsAdapter struct{ m *integrations.Module }

var _ app.Connections = connectionsAdapter{}

func (a connectionsAdapter) ByKey(ctx context.Context, key string) (app.Widget, error) {
	c, err := a.m.ResolveWebhook(ctx, key)
	if err != nil {
		return app.Widget{}, keyError(err)
	}
	if c.Provider != Key {
		return app.Widget{}, domain.ErrBadKey
	}
	return app.Widget{TenantID: c.TenantID, ConnectionID: c.ID}, nil
}

func (a connectionsAdapter) Secrets(ctx context.Context, key string) (domain.Secrets, error) {
	c, creds, err := a.m.ResolveWebhookSecrets(ctx, key)
	if err != nil {
		return domain.Secrets{}, keyError(err)
	}
	if c.Provider != Key {
		return domain.Secrets{}, domain.ErrBadKey
	}
	return domain.SecretsFrom(creds), nil
}

// keyError hides why a key is not accepted: malformed, unknown and disconnected look the same.
func keyError(err error) error {
	if errors.Is(err, integrations.ErrNotFound) {
		return domain.ErrBadKey
	}
	return err
}

type inboxesAdapter struct{ m *inboxes.Module }

var _ app.Inboxes = inboxesAdapter{}

func (a inboxesAdapter) ByConnection(ctx context.Context, connection uuid.UUID) (app.Inbox, error) {
	in, err := a.m.ByConnection(ctx, connection)
	if errors.Is(err, inboxes.ErrNotFound) {
		return app.Inbox{}, domain.ErrNotFound
	}
	if err != nil {
		return app.Inbox{}, err
	}
	return app.Inbox{ID: in.ID, Name: in.Name, Archived: in.Archived(), FileKinds: append([]string{}, in.IncomingFileKinds...)}, nil
}

func (a inboxesAdapter) Members(ctx context.Context, inbox uuid.UUID) ([]uuid.UUID, error) {
	return a.m.MemberUserIDs(ctx, inbox)
}

type agentsAdapter struct {
	assignments *assignments.Module
	identity    *identity.Module
}

var _ app.Agents = agentsAdapter{}

func (a agentsAdapter) Receiving(ctx context.Context, users []uuid.UUID) ([]uuid.UUID, error) {
	if a.assignments == nil || len(users) == 0 {
		return nil, nil
	}
	return a.assignments.Receiving(ctx, users)
}

// Names are display names only: a visitor never sees an agent's email.
func (a agentsAdapter) Names(ctx context.Context, users []uuid.UUID) (map[uuid.UUID]string, error) {
	got, err := a.identity.UsersByIDsTx(ctx, users)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]string, len(got))
	for id, u := range got {
		if u.DisplayName != "" {
			out[id] = u.DisplayName
		}
	}
	return out, nil
}

type contactsAdapter struct{ m *contacts.Module }

var _ app.Contacts = contactsAdapter{}

func toContact(c contacts.Contact) app.Contact {
	return app.Contact{ID: c.ID, Name: c.Name, Email: c.Email, Phone: c.Phone, Blocked: c.IsBlocked()}
}

func (a contactsAdapter) Resolve(ctx context.Context, connection uuid.UUID, externalID string) (app.Contact, error) {
	res, err := a.m.ResolveByIdentity(ctx, contacts.ResolveInput{ConnectionID: connection, ExternalID: externalID})
	if err != nil {
		return app.Contact{}, err
	}
	return toContact(res.Contact), nil
}

func (a contactsAdapter) SetFields(ctx context.Context, contact uuid.UUID, name, email, phone string, proved bool) (app.Contact, error) {
	cf := contacts.ChannelFields{Name: name, Email: email, Phone: phone, Source: contacts.SourceWidget}
	if proved {
		cf.ProvedBy = contacts.ProvedBySite
	}
	c, err := a.m.SetChannelFieldsFrom(ctx, contact, cf)
	var ve *contacts.ValidationError
	if errors.As(err, &ve) {
		out := &domain.ValidationError{}
		for _, f := range ve.Fields {
			out.Fields = append(out.Fields, domain.FieldError{Field: f.Field, Code: f.Code})
		}
		return app.Contact{}, out
	}
	if err != nil {
		return app.Contact{}, err
	}
	return toContact(c), nil
}

func (a contactsAdapter) Link(ctx context.Context, contact, connection uuid.UUID, externalID string) (app.Contact, error) {
	c, err := a.m.LinkIdentity(ctx, contact, connection, externalID)
	if err != nil {
		return app.Contact{}, err
	}
	return toContact(c), nil
}

func (a contactsAdapter) Get(ctx context.Context, contact uuid.UUID) (app.Contact, error) {
	c, err := a.m.Get(ctx, contact)
	if err != nil {
		return app.Contact{}, err
	}
	return toContact(c), nil
}

type conversationsAdapter struct{ m *conversations.Module }

var _ app.Conversations = conversationsAdapter{}

func toConversation(c conversations.Conversation) app.Conversation {
	return app.Conversation{
		ID: c.ID, Status: string(c.Status), Resolved: c.Status == conversations.StatusResolved,
		LastSeq: c.LastSeq, Version: c.Version,
	}
}

func toMessage(m conversations.Message) app.Message {
	body := m.Body
	if m.Format == conversations.FormatMarkdown {
		// The widget shows text (spec 0039): the visitor reads the words without the marks.
		body = richtext.Plain(body)
	}
	out := app.Message{
		ID: m.ID, Seq: m.Seq, Incoming: m.Direction == conversations.DirectionIncoming, Body: body,
		SenderID: m.SenderID, Delivery: string(m.Delivery), CreatedAt: m.CreatedAt,
		Edited: m.EditedAt != nil, Deleted: m.DeletedAt != nil,
	}
	for _, r := range m.Reactions {
		switch r.Actor {
		case conversations.ReactionContact:
			out.Reactions = append(out.Reactions, app.Reaction{Emoji: r.Emoji, Visitor: true})
		case conversations.ReactionBusiness:
			out.Reactions = append(out.Reactions, app.Reaction{Emoji: r.Emoji})
		}
	}
	// Spec 0079: the survey's message carries its id in the client id the surveys module gave it.
	if id := surveyOf(m); id != nil {
		out.SurveyID = id
	}
	if o := m.Options; o != nil {
		out.ChosenKey = o.ChosenKey
		for _, it := range o.Items {
			out.Options = append(out.Options, app.Option{Key: it.Key, Title: it.Title, Description: it.Description})
		}
	}
	if q := m.Quote; q != nil {
		out.Quote = &app.Quote{
			MessageID: q.ID, Available: q.Available && q.ContentType != conversations.ContentDeleted,
			Visitor: q.Direction == conversations.DirectionIncoming, Excerpt: q.Excerpt,
		}
	}
	for _, a := range m.Attachments {
		out.Attachments = append(out.Attachments, app.File{
			ID: a.ID, Kind: a.Kind, Filename: a.Filename, ContentType: a.ContentType, Size: a.Size,
			Status: a.Status, FailureReason: a.FailureReason,
		})
	}
	return out
}

// surveyPrefix starts the client id of a satisfaction survey's message (spec 0042).
const surveyPrefix = "csat:"

func surveyOf(m conversations.Message) *uuid.UUID {
	if m.Direction == conversations.DirectionIncoming || m.ClientMessageID == nil {
		return nil
	}
	rest, ok := strings.CutPrefix(*m.ClientMessageID, surveyPrefix)
	if !ok {
		return nil
	}
	id, err := uuid.Parse(rest)
	if err != nil {
		return nil
	}
	return &id
}

// UseSurveys connects the satisfaction surveys: a survey shows as a card in the chat (spec 0079).
func (m *Module) UseSurveys(s Surveys) { m.svc.UseSurveys(s) }

// Surveys is what the widget needs of the satisfaction surveys (spec 0079).
type Surveys = app.Surveys

// Survey is a satisfaction survey as the visitor answers it in the chat (spec 0079).
type Survey = app.Survey

func convError(err error) error {
	if errors.Is(err, conversations.ErrNotFound) {
		return domain.ErrNotFound
	}
	return err
}

func (a conversationsAdapter) Latest(ctx context.Context, inbox, contact uuid.UUID) (app.Conversation, error) {
	c, err := a.m.LatestForContact(ctx, inbox, contact)
	if err != nil {
		return app.Conversation{}, convError(err)
	}
	return toConversation(c), nil
}

func (a conversationsAdapter) Record(ctx context.Context, in app.Incoming) (app.Message, uuid.UUID, bool, error) {
	msg := conversations.IncomingMessage{
		Inbox: in.Inbox, Contact: in.Contact, Connection: in.Connection, ProviderMessageID: in.ProviderID, Body: in.Body,
		Uploads: in.Files, Visitor: in.Visitor, ReplyTo: in.ReplyTo,
	}
	if o := in.Option; o != nil {
		msg.OptionPayload = conversations.OptionPayload(o.MessageID, o.Key)
	}
	m, created, err := a.m.RecordIncoming(ctx, msg)
	if errors.Is(err, conversations.ErrAttachmentNotAvailable) {
		return app.Message{}, uuid.Nil, false, domain.ErrAttachmentNotAvailable
	}
	if errors.Is(err, conversations.ErrInvalidMessage) {
		return app.Message{}, uuid.Nil, false, &domain.ValidationError{Fields: []domain.FieldError{{Field: "body", Code: domain.CodeInvalid}}}
	}
	if err != nil {
		return app.Message{}, uuid.Nil, false, err
	}
	return toMessage(m), m.ConversationID, created, nil
}

func (a conversationsAdapter) Messages(ctx context.Context, inbox, contact, conversation uuid.UUID, before, after int64, limit int) ([]app.Message, bool, error) {
	ms, more, err := a.m.ContactMessages(ctx, inbox, contact, conversation, before, after, limit)
	if err != nil {
		return nil, false, convError(err)
	}
	// conversations returns the newest first; the widget reads them oldest first.
	out := make([]app.Message, 0, len(ms))
	for i := len(ms) - 1; i >= 0; i-- {
		if ms[i].Kind == conversations.KindMessage {
			out = append(out, toMessage(ms[i]))
		}
	}
	return out, more, nil
}

func (a conversationsAdapter) React(ctx context.Context, inbox, contact, conversation, message uuid.UUID, emoji string) error {
	err := a.m.VisitorReact(ctx, inbox, contact, conversation, message, emoji)
	if errors.Is(err, conversations.ErrInvalidReaction) {
		return &domain.ValidationError{Fields: []domain.FieldError{{Field: "emoji", Code: domain.CodeInvalid}}}
	}
	return convError(err)
}

func (a conversationsAdapter) Read(ctx context.Context, inbox, contact, conversation uuid.UUID, seq int64) error {
	_, err := a.m.ContactRead(ctx, inbox, contact, conversation, seq)
	return convError(err)
}

func (a conversationsAdapter) Resolve(ctx context.Context, inbox, contact, conversation uuid.UUID, version int32) (app.Conversation, error) {
	c, _, err := a.m.ContactResolve(ctx, inbox, contact, conversation, version)
	if err != nil {
		return app.Conversation{}, convError(err)
	}
	return toConversation(c), nil
}

func (a conversationsAdapter) Visible(ctx context.Context, inbox, contact, message uuid.UUID) error {
	return convError(a.m.ContactSees(ctx, inbox, contact, message))
}

type typingAdapter struct{}

var _ app.Typing = typingAdapter{}

// VisitorTyping publishes in the transaction of ctx: the agents see it when the call ends.
func (typingAdapter) VisitorTyping(ctx context.Context, inbox, conversation, contact uuid.UUID, on bool) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	return realtime.Publish(ctx, realtime.Event{
		Type: realtime.ConversationTyping, TenantID: tenant, InboxID: inbox, ConversationID: conversation,
		ContactID: contact, Actor: realtime.ActorVisitor, Typing: on,
	})
}

type adminAdapter struct{}

var _ app.Admin = adminAdapter{}

func (adminAdapter) Authorize(ctx context.Context) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, tenancy.PermInboxesManage) // an *httpx.Error as is
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: m.TenantID, UserID: m.UserID}, nil
}

type panelAdapter struct {
	inboxes      *inboxes.Module
	integrations *integrations.Module
	tx           *tx.Runner
}

var _ app.Panel = panelAdapter{}

func (a panelAdapter) Connection(ctx context.Context, inbox uuid.UUID) (uuid.UUID, error) {
	in, err := a.inboxes.Get(ctx, inbox)
	if errors.Is(err, inboxes.ErrNotFound) {
		return uuid.Nil, domain.ErrNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}
	c, err := a.integrations.Get(ctx, in.ConnectionID)
	if errors.Is(err, integrations.ErrNotFound) {
		return uuid.Nil, domain.ErrNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}
	if c.Provider != Key {
		return uuid.Nil, domain.ErrNotFound
	}
	return c.ID, nil
}

func lastSegment(u string) string {
	if i := strings.LastIndexByte(u, '/'); i >= 0 {
		return u[i+1:]
	}
	return u
}

// Key is the last segment of the webhook URL: the public key is the connection's webhook
// token (it carries the company and is stored hashed, with rotation and grace of 0023).
func (a panelAdapter) Key(ctx context.Context, connection uuid.UUID) (string, error) {
	var key string
	err := a.tx.WithTenant(ctx, func(ctx context.Context) error {
		d, err := a.integrations.Details(ctx, connection)
		if err != nil {
			return err
		}
		if d.WebhookURL == "" {
			return errors.New("webchat: the widget key cannot be read")
		}
		key = lastSegment(d.WebhookURL)
		return nil
	})
	return key, err
}

func (a panelAdapter) Secrets(ctx context.Context, connection uuid.UUID) (domain.Secrets, error) {
	s, err := a.integrations.SendingCredentials(ctx, connection)
	if err != nil {
		return domain.Secrets{}, err
	}
	return domain.SecretsFrom(s.Credentials), nil
}

func (a panelAdapter) ReplaceSecrets(ctx context.Context, connection uuid.UUID, creds map[string]string) error {
	p, err := a.integrations.PrepareReplacement(ctx, connection, creds)
	if err != nil {
		return err
	}
	return a.tx.WithTenant(ctx, func(ctx context.Context) error {
		_, err := a.integrations.ReplaceCredentialsTx(ctx, connection, p)
		return err
	})
}
