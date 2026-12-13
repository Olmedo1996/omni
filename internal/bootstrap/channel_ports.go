package bootstrap

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/inboxes"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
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
	return channels.Connection{ID: c.ID, TenantID: c.TenantID, Provider: c.Provider}, creds, nil
}

// channelContacts lets channels resolve the contact of a sender without importing contacts'
// internals. It runs in the transaction of ctx.
type channelContacts struct{ contacts *contacts.Module }

var _ channels.Contacts = channelContacts{}

func (c channelContacts) ResolveByIdentity(ctx context.Context, in channels.ResolveInput) (channels.Resolved, error) {
	res, err := c.contacts.ResolveByIdentity(ctx, contacts.ResolveInput{
		ConnectionID: in.ConnectionID, ExternalID: in.ExternalID, ProfileName: in.ProfileName,
	})
	if err != nil {
		return channels.Resolved{}, err
	}
	return channels.Resolved{ContactID: res.Contact.ID, Blocked: res.Blocked}, nil
}

// conversationInboxes answers the conversations module what it needs of inboxes. It runs in
// the transaction of ctx.
type conversationInboxes struct{ inboxes *inboxes.Module }

var _ conversations.Inboxes = conversationInboxes{}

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

// conversationContacts answers whether an agent may write to a contact.
type conversationContacts struct{ contacts *contacts.Module }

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

// conversationSink turns an accepted inbound event into a conversation (spec 0011). The
// message itself is stored by spec 0012 in the same place. It runs in the transaction of
// the receipt.
type conversationSink struct {
	conversations *conversations.Module
	inboxes       *inboxes.Module
}

var _ channels.Sink = conversationSink{}

func (s conversationSink) Accept(ctx context.Context, a channels.Accepted) error {
	if a.Event.Kind != channels.KindMessage {
		return nil // delivery states need a message to attach to (spec 0012)
	}
	inbox, err := s.inboxes.ByConnection(ctx, a.ConnectionID)
	if err != nil {
		return err
	}
	_, err = s.conversations.FindOrCreateForIncoming(ctx, inbox.ID, a.ContactID)
	return err
}
