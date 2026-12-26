package bootstrap

import (
	"context"
	"errors"
	"fmt"

	"github.com/Olmedo1996/omni/internal/modules/channels/telegram"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/platform/richtext"
)

// The edits and deletions of sent messages (spec 0055), routed like the sends. A provider
// that cannot change messages refuses for good.

var _ conversations.MessageChanger = providerDeliverer{}

func (d providerDeliverer) changer(provider string) (conversations.MessageChanger, error) {
	c, ok := d[provider].(conversations.MessageChanger)
	if !ok {
		return nil, fmt.Errorf("provider %q cannot change messages: %w", provider, &conversations.PermanentError{Code: "provider_unavailable"})
	}
	return c, nil
}

// EditSent routes the edit to the provider of the connection.
func (d providerDeliverer) EditSent(ctx context.Context, r conversations.ChangeRequest) error {
	c, err := d.changer(r.Provider)
	if err != nil {
		return err
	}
	return c.EditSent(ctx, r)
}

// DeleteSent routes the deletion to the provider of the connection.
func (d providerDeliverer) DeleteSent(ctx context.Context, r conversations.ChangeRequest) error {
	c, err := d.changer(r.Provider)
	if err != nil {
		return err
	}
	return c.DeleteSent(ctx, r)
}

// EditSent accepts every edit, like the simulator accepts every message.
func (simulatorDeliverer) EditSent(context.Context, conversations.ChangeRequest) error { return nil }

// DeleteSent accepts every deletion.
func (simulatorDeliverer) DeleteSent(context.Context, conversations.ChangeRequest) error { return nil }

// changeSender reads the bot of the connection for an edit or a deletion.
func (d telegramDeliverer) changeSender(ctx context.Context, r conversations.ChangeRequest) (telegram.Sender, func(error) error, error) {
	s, err := d.integrations.SendingCredentials(ctx, r.ConnectionID)
	switch {
	case errors.Is(err, integrations.ErrNotFound):
		return telegram.Sender{}, nil, conversations.ErrNotConnected
	case err != nil:
		return telegram.Sender{}, nil, err
	case s.Connection.CredentialsState == integrations.CredentialsInvalid:
		return telegram.Sender{}, nil, conversations.ErrCredentialsInvalid
	}
	classify := func(err error) error {
		switch {
		case err == nil, errors.Is(err, telegram.ErrNotChanged):
			return nil
		case errors.Is(err, telegram.ErrBadRecipient):
			return &conversations.PermanentError{Code: "invalid_recipient"}
		case errors.Is(err, telegram.ErrBadText):
			return &conversations.PermanentError{Code: "invalid_text"}
		}
		e, ok := telegram.AsError(err)
		if !ok {
			return err
		}
		switch e.Class {
		case telegram.ClassRetry, telegram.ClassUnknown:
			return err
		case telegram.ClassToken:
			if _, merr := d.integrations.MarkCredentialsInvalid(ctx, r.ConnectionID, s.Connection.CredentialsVersion); merr != nil {
				return merr
			}
			return conversations.ErrCredentialsInvalid
		}
		return &conversations.PermanentError{Code: e.Code}
	}
	return telegram.Sender{API: d.api, Token: s.Credentials[telegram.FieldBotToken]}, classify, nil
}

// EditSent changes the text of the bot's message with editMessageText, converted like a
// send. Telegram already having that text is a success.
func (d telegramDeliverer) EditSent(ctx context.Context, r conversations.ChangeRequest) error {
	sender, classify, err := d.changeSender(ctx, r)
	if err != nil {
		return err
	}
	dr, html := converted(ctx, "telegram", conversations.DeliveryRequest{Body: r.Body, Format: r.Format}, richtext.TelegramHTML)
	sender.HTML = html
	return classify(sender.EditText(ctx, r.ProviderMessageID, dr.Body))
}

// DeleteSent deletes the bot's message with deleteMessage. A message Telegram no longer
// has is already gone.
func (d telegramDeliverer) DeleteSent(ctx context.Context, r conversations.ChangeRequest) error {
	sender, classify, err := d.changeSender(ctx, r)
	if err != nil {
		return err
	}
	return classify(sender.DeleteMessage(ctx, r.ProviderMessageID))
}
