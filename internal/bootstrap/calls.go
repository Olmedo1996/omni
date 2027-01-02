package bootstrap

import (
	"context"
	"errors"
	"io"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Olmedo1996/omni/internal/modules/ai"
	"github.com/Olmedo1996/omni/internal/modules/assignments"
	"github.com/Olmedo1996/omni/internal/modules/attachments"
	"github.com/Olmedo1996/omni/internal/modules/automations"
	"github.com/Olmedo1996/omni/internal/modules/calls"
	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp"
	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/inboxes"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// callModules are the modules the calls of spec 0069 work with.
type callModules struct {
	conversations *conversations.Module
	contacts      *contacts.Module
	inboxes       *inboxes.Module
	integrations  *integrations.Module
	assignments   *assignments.Module
	automations   *automations.Module
	attachments   *attachments.Module // nil records no call
	ai            *ai.Module
}

// newCalls wires WhatsApp calls (spec 0069): the API process rings and answers them, the
// worker process runs the provider actions, the missed-call messages and the sweep, and
// both apply the call notices of the webhook receipts.
func newCalls(cfg config.Config, pool *pgxpool.Pool, logger *slog.Logger, inserter *jobs.Client, m callModules) *calls.Module {
	d := calls.Deps{
		Pool: pool, Logger: logger,
		Conversations: callConversations{conversations: m.conversations, contacts: m.contacts},
		Inboxes:       callInboxes{inboxes: m.inboxes, integrations: m.integrations},
		Presence:      m.assignments,
		Hours:         callHours{automations: m.automations},
		Provider:      callProvider{integrations: m.integrations, graph: graphClient(cfg)},
	}
	if m.attachments != nil && m.attachments.Enabled() {
		d.Recordings = callRecordings{attachments: m.attachments, conversations: m.conversations, ai: m.ai}
	}
	if inserter != nil {
		d.Jobs = inserter
	}
	return calls.New(d)
}

// callConversations is the calls.Conversations port over the conversations and contacts
// modules.
type callConversations struct {
	conversations *conversations.Module
	contacts      *contacts.Module
}

var _ calls.Conversations = callConversations{}

func (c callConversations) FindOrCreate(ctx context.Context, inbox, contact uuid.UUID) (uuid.UUID, error) {
	o, err := c.conversations.FindOrCreateForIncoming(ctx, inbox, contact)
	if err != nil {
		return uuid.Nil, err
	}
	return o.Conversation.ID, nil
}

func (c callConversations) CallEvent(ctx context.Context, l calls.CallLine) error {
	return c.conversations.CallEvent(ctx, conversations.CallLine{
		Conversation: l.Conversation, Call: l.Call, Kind: l.Kind, Fields: l.Fields, Actor: l.Actor, At: l.At,
	})
}

func (c callConversations) CanSee(ctx context.Context, conversation uuid.UUID) (bool, error) {
	return c.conversations.CanSee(ctx, conversation)
}

func (c callConversations) Claim(ctx context.Context, conversation uuid.UUID) error {
	return c.conversations.ClaimIfFree(ctx, conversation)
}

func (c callConversations) SendMissed(ctx context.Context, conversation uuid.UUID, text, clientID string) (bool, string, error) {
	return c.conversations.SendMissedCall(ctx, conversation, text, clientID)
}

func (c callConversations) Infos(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]calls.ConversationInfo, error) {
	cs, err := c.conversations.ByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]calls.ConversationInfo, len(cs))
	names := map[uuid.UUID]string{}
	for _, cv := range cs {
		name, ok := names[cv.ContactID]
		if !ok {
			ct, found, err := c.contacts.ContactForCampaign(ctx, cv.ContactID)
			if err != nil {
				return nil, err
			}
			if found {
				name = contactLabel(ct.Name, ct.Phone, ct.Email)
			}
			names[cv.ContactID] = name
		}
		out[cv.ID] = calls.ConversationInfo{ID: cv.ID, InboxID: cv.InboxID, ContactID: cv.ContactID, Number: cv.Number,
			ContactName: name, AssigneeID: cv.AssigneeID}
	}
	return out, nil
}

// contactLabel is how a contact is named: its name, else its phone, else its email.
func contactLabel(vs ...*string) string {
	for _, v := range vs {
		if v != nil && *v != "" {
			return *v
		}
	}
	return ""
}

// callInboxes is the calls.Inboxes port over the inboxes and integrations modules.
type callInboxes struct {
	inboxes      *inboxes.Module
	integrations *integrations.Module
}

var _ calls.Inboxes = callInboxes{}

func (c callInboxes) Inbox(ctx context.Context, id uuid.UUID) (calls.Inbox, error) {
	in, err := c.inboxes.Get(ctx, id)
	if errors.Is(err, inboxes.ErrNotFound) {
		return calls.Inbox{}, calls.ErrNotFound
	}
	if err != nil {
		return calls.Inbox{}, err
	}
	conn, err := c.integrations.Get(ctx, in.ConnectionID)
	if errors.Is(err, integrations.ErrNotFound) {
		return calls.Inbox{}, calls.ErrNotFound
	}
	if err != nil {
		return calls.Inbox{}, err
	}
	return calls.Inbox{ID: in.ID, ConnectionID: in.ConnectionID, Name: in.Name, Provider: conn.Provider}, nil
}

func (c callInboxes) Members(ctx context.Context, inbox uuid.UUID) ([]uuid.UUID, error) {
	return c.inboxes.MemberUserIDs(ctx, inbox)
}

func (c callInboxes) Visible(ctx context.Context, a calls.Actor) ([]uuid.UUID, error) {
	return c.inboxes.VisibleIDs(ctx, a.UserID, a.Admin)
}

func (c callInboxes) Names(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := make(map[uuid.UUID]string, len(ids))
	for _, id := range ids {
		if _, ok := out[id]; ok {
			continue
		}
		in, err := c.inboxes.Get(ctx, id)
		if errors.Is(err, inboxes.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out[id] = in.Name
	}
	return out, nil
}

// callHours reads the business hours of an inbox from automations (spec 0031).
type callHours struct{ automations *automations.Module }

func (c callHours) InboxHours(ctx context.Context, inbox uuid.UUID) (calls.BusinessHours, error) {
	days, loc, err := c.automations.InboxHours(ctx, inbox)
	if err != nil {
		return calls.BusinessHours{}, err
	}
	h := calls.BusinessHours{Zone: loc}
	for _, d := range days {
		h.Days = append(h.Days, calls.BusinessDay{Mode: d.Mode, Opens: d.Opens, Closes: d.Closes})
	}
	return h, nil
}

// callProvider is the calls.Provider port over WhatsApp's Calling API, with the keys of the
// inbox's connection.
type callProvider struct {
	integrations *integrations.Module
	graph        *whatsapp.Client
}

var _ calls.Provider = callProvider{}

func (p callProvider) credentials(ctx context.Context, tenant, connection uuid.UUID) (token, phone string, err error) {
	ctx = ptenancy.WithTenantID(ctx, tenant)
	s, err := p.integrations.SendingCredentials(ctx, connection)
	if err != nil {
		return "", "", err
	}
	if s.Connection.Provider != whatsapp.Key {
		return "", "", calls.ErrNotFound
	}
	return s.Credentials[whatsapp.FieldAccessToken], s.Connection.ExternalID, nil
}

func (p callProvider) action(ctx context.Context, tenant, connection uuid.UUID, callID, action, sdp string) error {
	token, phone, err := p.credentials(ctx, tenant, connection)
	if err != nil {
		return err
	}
	return p.graph.CallAction(ctx, token, phone, callID, action, sdp)
}

// Answer pre-accepts the call, so that the media starts to flow, then accepts it.
func (p callProvider) Answer(ctx context.Context, tenant, connection uuid.UUID, callID, sdp string) error {
	token, phone, err := p.credentials(ctx, tenant, connection)
	if err != nil {
		return err
	}
	if err := p.graph.CallAction(ctx, token, phone, callID, whatsapp.CallPreAccept, sdp); err != nil {
		return err
	}
	return p.graph.CallAction(ctx, token, phone, callID, whatsapp.CallAccept, sdp)
}

func (p callProvider) Reject(ctx context.Context, tenant, connection uuid.UUID, callID string) error {
	return p.action(ctx, tenant, connection, callID, whatsapp.CallReject, "")
}

func (p callProvider) Terminate(ctx context.Context, tenant, connection uuid.UUID, callID string) error {
	return p.action(ctx, tenant, connection, callID, whatsapp.CallTerminate, "")
}

func (p callProvider) ApplySettings(ctx context.Context, tenant, connection uuid.UUID, s calls.ProviderSettings) error {
	token, phone, err := p.credentials(ctx, tenant, connection)
	if err != nil {
		return err
	}
	cs := whatsapp.CallSettings{Enabled: s.Enabled, CallbackPermission: s.CallbackPermission}
	if s.Weekly != nil {
		h := &whatsapp.CallHours{TimeZone: s.TimeZone}
		for _, w := range s.Weekly {
			h.Weekly = append(h.Weekly, whatsapp.CallRange{Day: w.Day, Open: w.Open, Close: w.Close})
		}
		cs.Hours = h
	}
	return p.graph.SetCallSettings(ctx, token, phone, cs)
}

// Address is the contact's WhatsApp id on the connection: the identity omni answers to.
func (c callConversations) Address(ctx context.Context, contact, connection uuid.UUID) (string, error) {
	id, err := c.contacts.ReplyIdentity(ctx, contact, connection)
	if errors.Is(err, contacts.ErrNotFound) || (err == nil && id.ExternalID == "") {
		return "", calls.ErrNoAddress
	}
	if err != nil {
		return "", err
	}
	return id.ExternalID, nil
}

// Call starts a call to the customer; Meta's 138006 means the customer has not allowed it.
func (p callProvider) Call(ctx context.Context, tenant, connection uuid.UUID, to, sdp string) (string, error) {
	token, phone, err := p.credentials(ctx, tenant, connection)
	if err != nil {
		return "", err
	}
	id, err := p.graph.StartCall(ctx, token, phone, to, sdp)
	var ge *whatsapp.Error
	if errors.As(err, &ge) && ge.Code == whatsapp.CodeNoCallPermission {
		return "", calls.ErrPermissionNeeded
	}
	return id, err
}

func (p callProvider) AskPermission(ctx context.Context, tenant, connection uuid.UUID, to, text string) error {
	token, phone, err := p.credentials(ctx, tenant, connection)
	if err != nil {
		return err
	}
	_, err = p.graph.SendCallPermissionRequest(ctx, token, phone, to, text)
	return err
}

func (p callProvider) Permission(ctx context.Context, tenant, connection uuid.UUID, to string) (calls.ProviderPermission, error) {
	token, phone, err := p.credentials(ctx, tenant, connection)
	if err != nil {
		return calls.ProviderPermission{}, err
	}
	cp, err := p.graph.GetCallPermission(ctx, token, phone, to)
	if err != nil {
		return calls.ProviderPermission{}, err
	}
	out := calls.ProviderPermission{Status: calls.PermissionNone, ExpiresAt: cp.ExpiresAt, CanRequest: cp.CanRequest, CanCall: cp.CanCall}
	switch cp.Status {
	case "temporary":
		out.Status = calls.PermissionTemporary
	case "permanent":
		out.Status = calls.PermissionPermanent
	}
	return out, nil
}

// callRecordings keeps the recordings of calls (spec 0069 part 3) as the agent's files of the
// conversation, a note of omni that carries them, and the AI's transcript.
type callRecordings struct {
	attachments   *attachments.Module
	conversations *conversations.Module
	ai            *ai.Module
}

var _ calls.Recordings = callRecordings{}

func (r callRecordings) MaxBytes() int64 { return r.attachments.MaxBytes() }

func (r callRecordings) Store(ctx context.Context, tenant, conversation, agent uuid.UUID, filename string, body io.Reader) (uuid.UUID, error) {
	a, err := r.attachments.Upload(ctx, attachments.UploadInput{
		TenantID: tenant, ByType: attachments.ByUser, ByID: agent, ConversationID: &conversation, Filename: filename, Body: body,
	})
	switch {
	case errors.Is(err, attachments.ErrTooLarge):
		return uuid.Nil, calls.ErrRecordingTooLarge
	case errors.Is(err, attachments.ErrTypeNotAllowed), errors.Is(err, attachments.ErrKindNotAccepted):
		return uuid.Nil, calls.ErrRecordingType
	case err != nil:
		return uuid.Nil, err
	}
	return a.ID, nil
}

func (r callRecordings) Note(ctx context.Context, conversation, agent, file uuid.UUID, clientID string) error {
	return r.conversations.SendCallRecording(ctx, conversation, agent, file, clientID)
}

func (r callRecordings) Transcribe(ctx context.Context, tenant, file uuid.UUID) error {
	if r.ai == nil {
		return nil
	}
	return r.ai.TranscribeFile(ctx, tenant, file)
}
