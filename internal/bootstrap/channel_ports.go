package bootstrap

import (
	"context"
	"errors"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/contacts"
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
