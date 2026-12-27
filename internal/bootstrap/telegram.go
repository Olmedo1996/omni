package bootstrap

import (
	"context"
	"errors"
	"fmt"

	"github.com/Olmedo1996/omni/internal/platform/richtext"

	"github.com/Olmedo1996/omni/internal/modules/attachments"
	"github.com/Olmedo1996/omni/internal/modules/channels/telegram"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/platform/config"
)

// telegramDeliverer is the outbound side of the Telegram Bot API (spec 0021 §5.4). Like
// whatsappDeliverer, it reads the credentials in a short transaction of its own and calls
// Telegram with none open:
//
//   - retry class (429, 5xx, network before writing): a plain error, River retries;
//   - unknown class (written, no usable answer): conversations.ErrDeliveryUnknown, never
//     retried, because sendMessage has no idempotency key;
//   - token class (401, 404): the credentials are marked invalid for the version read and
//     the message fails with credentials_invalid;
//   - anything else: a permanent failure with the code (blocked, chat_not_found…).
type telegramDeliverer struct {
	integrations *integrations.Module
	api          *telegram.Client
	files        *attachments.Module // spec 0029; nil sends no files
}

var _ conversations.Deliverer = telegramDeliverer{}

func (d telegramDeliverer) Deliver(ctx context.Context, r conversations.DeliveryRequest) (string, error) {
	if r.Template != nil {
		return "", &conversations.PermanentError{Code: "invalid_template"} // Telegram has no templates
	}
	s, err := d.integrations.SendingCredentials(ctx, r.ConnectionID)
	switch {
	case errors.Is(err, integrations.ErrNotFound):
		return "", &conversations.PermanentError{Code: "connection_inactive"}
	case err != nil:
		return "", err
	case s.Connection.CredentialsState == integrations.CredentialsInvalid:
		return "", &conversations.PermanentError{Code: telegram.FailureCredentials}
	}
	r, html := converted(ctx, "telegram", r, richtext.TelegramHTML)
	sender := telegram.Sender{API: d.api, Token: s.Credentials[telegram.FieldBotToken], HTML: html, ReplyTo: r.ReplyToRef}
	if r.Options != nil && len(r.Files) == 0 {
		for _, o := range r.Options.Items {
			sender.Keyboard = append(sender.Keyboard, telegram.Button{Text: o.Title, Data: o.Payload})
		}
	}
	var id string
	if len(r.Files) > 0 && d.files != nil {
		id, err = deliverFiles(ctx, d.files, r, telegramFiles{sender: sender, to: r.ContactRef})
	} else {
		id, err = sender.SendText(ctx, r.ContactRef, r.Body)
	}
	if err == nil {
		return id, nil
	}
	switch {
	case errors.Is(err, conversations.ErrPermanentDelivery):
		return "", err // already classified (a file that is no longer there)
	case errors.Is(err, telegram.ErrBadMedia):
		return "", &conversations.PermanentError{Code: "invalid_media"}
	case errors.Is(err, telegram.ErrBadRecipient):
		return "", &conversations.PermanentError{Code: "invalid_recipient"}
	case errors.Is(err, telegram.ErrBadText):
		return "", &conversations.PermanentError{Code: "invalid_text"}
	case errors.Is(err, telegram.ErrBadKeyboard):
		return "", &conversations.PermanentError{Code: "invalid_options"}
	}
	e, ok := telegram.AsError(err)
	if !ok {
		return "", err
	}
	switch e.Class {
	case telegram.ClassRetry:
		return "", err
	case telegram.ClassUnknown:
		return "", fmt.Errorf("telegram: %w", conversations.ErrDeliveryUnknown)
	case telegram.ClassToken:
		// A failure to record it is retried: the next attempt gets 401 again and records it.
		if _, merr := d.integrations.MarkCredentialsInvalid(ctx, r.ConnectionID, s.Connection.CredentialsVersion); merr != nil {
			return "", merr
		}
	}
	return "", &conversations.PermanentError{Code: e.Code}
}

// telegramClient is the Bot API client of the installation.
func telegramClient(cfg config.Config) *telegram.Client {
	return telegram.NewClient(cfg.Telegram.APIBaseURL)
}
