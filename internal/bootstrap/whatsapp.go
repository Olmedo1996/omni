package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/Olmedo1996/omni/internal/platform/richtext"

	"github.com/Olmedo1996/omni/internal/modules/attachments"
	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

// whatsappDeliverer is the outbound side of the WhatsApp Cloud API (spec 0020). It reads
// the credentials of the connection in a short transaction of its own, then calls Meta with
// none open, and turns Meta's answer into what conversations understands:
//
//   - retry class (rate limits, 5xx, network before writing): a plain error, River retries;
//   - unknown class (written, no answer): conversations.ErrDeliveryUnknown, never retried,
//     because Meta has no idempotency key and a retry could send it twice;
//   - token class (190): the credentials are marked invalid once, for the version read,
//     and the message fails with the code;
//   - anything else: a permanent failure with Meta's code.
type whatsappDeliverer struct {
	integrations *integrations.Module
	graph        *whatsapp.Client
	files        *attachments.Module // spec 0029; nil sends no files
}

var _ conversations.Deliverer = whatsappDeliverer{}

func (d whatsappDeliverer) Deliver(ctx context.Context, r conversations.DeliveryRequest) (string, error) {
	s, err := d.integrations.SendingCredentials(ctx, r.ConnectionID)
	switch {
	case errors.Is(err, integrations.ErrNotFound):
		return "", &conversations.PermanentError{Code: "connection_inactive"}
	case err != nil:
		return "", err
	case s.Connection.CredentialsState == integrations.CredentialsInvalid:
		// Fail fast: Meta would refuse it again, and every refusal counts against the app.
		return "", &conversations.PermanentError{Code: "credentials_invalid"}
	}
	sender := whatsapp.Sender{
		Graph: d.graph, PhoneNumberID: s.Connection.ExternalID, AccessToken: s.Credentials[whatsapp.FieldAccessToken],
		ReplyTo: r.ReplyToRef,
	}
	r, _ = converted(ctx, "whatsapp", r, richtext.WhatsApp)
	var id string
	switch t := r.Template; {
	case t != nil:
		id, err = sender.SendTemplate(ctx, r.ContactRef, whatsapp.TemplateSend{
			Name: t.Name, Language: t.Language, Named: namedVariables(t.Variables), Variables: t.Variables,
		})
	case len(r.Files) > 0 && d.files != nil:
		id, err = deliverFiles(ctx, d.files, r, whatsappFiles{sender: sender, to: r.ContactRef})
	case r.Options != nil:
		choices := make([]whatsapp.Choice, len(r.Options.Items))
		for i, o := range r.Options.Items {
			choices[i] = whatsapp.Choice{ID: o.Payload, Title: o.Title, Description: o.Description}
		}
		id, err = sender.SendOptions(ctx, r.ContactRef, r.Body, choices, r.Options.List, r.Options.ListButton)
	default:
		id, err = sender.SendText(ctx, r.ContactRef, r.Body)
	}
	if err == nil {
		return id, nil
	}
	return "", d.failure(ctx, r, s.Connection.CredentialsVersion, err)
}

func (d whatsappDeliverer) failure(ctx context.Context, r conversations.DeliveryRequest, version int32, err error) error {
	switch {
	case errors.Is(err, whatsapp.ErrBadRecipient):
		return &conversations.PermanentError{Code: "invalid_recipient"}
	case errors.Is(err, whatsapp.ErrBadText):
		return &conversations.PermanentError{Code: "invalid_text"}
	case errors.Is(err, whatsapp.ErrBadChoices):
		return &conversations.PermanentError{Code: "invalid_options"}
	case errors.Is(err, whatsapp.ErrBadTemplate):
		return &conversations.PermanentError{Code: "invalid_template"}
	case errors.Is(err, whatsapp.ErrBadMedia):
		return &conversations.PermanentError{Code: "invalid_media"}
	case errors.Is(err, conversations.ErrPermanentDelivery):
		return err // already classified (a file that is no longer there)
	}
	e, ok := whatsapp.AsError(err)
	if !ok {
		return err
	}
	switch e.Class {
	case whatsapp.ClassRetry:
		return err
	case whatsapp.ClassUnknown:
		return fmt.Errorf("whatsapp: %w", conversations.ErrDeliveryUnknown)
	case whatsapp.ClassToken:
		// A failure to record it is retried: the next attempt gets 190 again and records it.
		if _, merr := d.integrations.MarkCredentialsInvalid(ctx, r.ConnectionID, version); merr != nil {
			return merr
		}
	}
	return &conversations.PermanentError{Code: e.CodeString()}
}

// namedVariables reports whether the values are keyed by name ({{first_name}}) rather
// than by position ({{1}}): Meta needs to know which.
func namedVariables(vars map[string]string) bool {
	for k := range vars {
		if _, err := strconv.Atoi(k); err != nil {
			return true
		}
	}
	return false
}
