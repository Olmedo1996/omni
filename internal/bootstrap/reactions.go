package bootstrap

import (
	"context"
	"errors"
	"fmt"

	"github.com/Olmedo1996/omni/internal/modules/channels/meta"
	"github.com/Olmedo1996/omni/internal/modules/channels/telegram"
	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

// React routes the company's reaction to the outbound adapter of its provider (spec
// 0045). A provider that cannot send reactions is a permanent failure.
func (d providerDeliverer) React(ctx context.Context, r conversations.ReactionRequest) (string, error) {
	dl, ok := d[r.Provider].(conversations.Reactor)
	if !ok {
		return "", fmt.Errorf("provider %q cannot react: %w", r.Provider, &conversations.PermanentError{Code: "provider_unavailable"})
	}
	return dl.React(ctx, r)
}

var _ conversations.Reactor = providerDeliverer{}

// React accepts every reaction, like the simulator accepts every message.
func (simulatorDeliverer) React(_ context.Context, r conversations.ReactionRequest) (string, error) {
	return "sim_r_" + r.ProviderMessageID + ":" + r.Emoji, nil
}

// React sends the reaction as a WhatsApp reaction message. A reply that may have been
// taken is retried: a reaction sent twice is the same reaction.
func (d whatsappDeliverer) React(ctx context.Context, r conversations.ReactionRequest) (string, error) {
	s, err := d.integrations.SendingCredentials(ctx, r.ConnectionID)
	switch {
	case errors.Is(err, integrations.ErrNotFound):
		return "", &conversations.PermanentError{Code: "connection_inactive"}
	case err != nil:
		return "", err
	case s.Connection.CredentialsState == integrations.CredentialsInvalid:
		return "", &conversations.PermanentError{Code: "credentials_invalid"}
	}
	sender := whatsapp.Sender{Graph: d.graph, PhoneNumberID: s.Connection.ExternalID, AccessToken: s.Credentials[whatsapp.FieldAccessToken]}
	id, err := sender.SendReaction(ctx, r.ContactRef, r.ProviderMessageID, r.Emoji)
	if err == nil {
		return id, nil
	}
	if errors.Is(err, whatsapp.ErrBadReaction) {
		return "", &conversations.PermanentError{Code: "invalid_reaction"}
	}
	ferr := d.failure(ctx, conversations.DeliveryRequest{ConnectionID: r.ConnectionID}, s.Connection.CredentialsVersion, err)
	if errors.Is(ferr, conversations.ErrDeliveryUnknown) {
		return "", fmt.Errorf("whatsapp: reaction outcome unknown, sending it again: %w", err)
	}
	return "", ferr
}

// React sends the account's reaction on Instagram (spec 0051 §5.5): only a heart.
func (d metaDeliverer) React(ctx context.Context, r conversations.ReactionRequest) (string, error) {
	s, err := d.integrations.SendingCredentials(ctx, r.ConnectionID)
	switch {
	case errors.Is(err, integrations.ErrNotFound):
		return "", &conversations.PermanentError{Code: "connection_inactive"}
	case err != nil:
		return "", err
	case s.Connection.CredentialsState == integrations.CredentialsInvalid:
		return "", &conversations.PermanentError{Code: "credentials_invalid"}
	}
	sender := meta.Sender{Client: d.client, Channel: d.channel, AccountID: s.Connection.ExternalID, Token: s.Credentials[meta.FieldAccessToken]}
	err = sender.SendReaction(ctx, r.ContactRef, r.ProviderMessageID, r.Emoji)
	switch {
	case err == nil:
		return "", nil
	case errors.Is(err, meta.ErrBadReaction):
		return "", &conversations.PermanentError{Code: "invalid_reaction"}
	case errors.Is(err, meta.ErrBadRecipient):
		return "", &conversations.PermanentError{Code: "invalid_recipient"}
	}
	e, ok := meta.AsError(err)
	if !ok {
		return "", err
	}
	switch e.Class {
	case meta.ClassRetry, meta.ClassUnknown:
		return "", err // a reaction sent twice is the same reaction
	case meta.ClassToken:
		if _, merr := d.integrations.MarkCredentialsInvalid(ctx, r.ConnectionID, s.Connection.CredentialsVersion); merr != nil {
			return "", merr
		}
	}
	return "", &conversations.PermanentError{Code: e.CodeString()}
}

// React sets the bot's reaction with setMessageReaction.
func (d telegramDeliverer) React(ctx context.Context, r conversations.ReactionRequest) (string, error) {
	s, err := d.integrations.SendingCredentials(ctx, r.ConnectionID)
	switch {
	case errors.Is(err, integrations.ErrNotFound):
		return "", &conversations.PermanentError{Code: "connection_inactive"}
	case err != nil:
		return "", err
	case s.Connection.CredentialsState == integrations.CredentialsInvalid:
		return "", &conversations.PermanentError{Code: telegram.FailureCredentials}
	}
	sender := telegram.Sender{API: d.api, Token: s.Credentials[telegram.FieldBotToken]}
	err = sender.SendReaction(ctx, r.ProviderMessageID, r.Emoji)
	if err == nil {
		return "", nil
	}
	if errors.Is(err, telegram.ErrBadRecipient) {
		return "", &conversations.PermanentError{Code: "invalid_recipient"}
	}
	e, ok := telegram.AsError(err)
	if !ok {
		return "", err
	}
	switch e.Class {
	case telegram.ClassRetry, telegram.ClassUnknown:
		return "", err
	case telegram.ClassToken:
		if _, merr := d.integrations.MarkCredentialsInvalid(ctx, r.ConnectionID, s.Connection.CredentialsVersion); merr != nil {
			return "", merr
		}
	}
	return "", &conversations.PermanentError{Code: e.Code}
}
