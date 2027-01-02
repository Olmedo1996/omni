package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/attachments"
	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/meta"
	"github.com/Olmedo1996/omni/internal/modules/channels/meta/metajobs"
	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/richtext"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// metaClient is the Messenger and Instagram client of the installation (spec 0051). Pointed
// at a fake Meta (outside production only), it reads files from the fake's host too.
func metaClient(cfg config.Config) *meta.Client {
	c := meta.NewClient(cfg.Meta.GraphBaseURL, cfg.Meta.InstagramBaseURL, cfg.Meta.GraphAPIVersion)
	c.AnyMediaHost = cfg.Env != config.Production && (cfg.Meta.GraphBaseURL != "" || cfg.Meta.InstagramBaseURL != "")
	return c
}

// metaChannels are the Meta channels the installation turned on.
func metaChannels(cfg config.Config) []string {
	var out []string
	if cfg.Meta.MessengerEnabled {
		out = append(out, meta.Messenger)
	}
	if cfg.Meta.InstagramEnabled {
		out = append(out, meta.Instagram)
	}
	return out
}

// isMeta reports whether the provider is Messenger or Instagram.
func isMeta(provider string) bool { return provider == meta.Messenger || provider == meta.Instagram }

// metaDeliverer is the outbound side of Messenger and Instagram (spec 0051 §5.5), like the
// WhatsApp one: credentials in a short transaction of their own, Meta with none open, and
// Meta's answer turned into what conversations understands.
type metaDeliverer struct {
	channel      string
	integrations *integrations.Module
	client       *meta.Client
	files        *attachments.Module // nil sends no files
}

var _ conversations.Deliverer = metaDeliverer{}

func (d metaDeliverer) Deliver(ctx context.Context, r conversations.DeliveryRequest) (string, error) {
	if r.Template != nil {
		return "", &conversations.PermanentError{Code: "invalid_template"} // no templates here
	}
	s, err := d.integrations.SendingCredentials(ctx, r.ConnectionID)
	switch {
	case errors.Is(err, integrations.ErrNotFound):
		return "", &conversations.PermanentError{Code: "connection_inactive"}
	case err != nil:
		return "", err
	case s.Connection.CredentialsState == integrations.CredentialsInvalid:
		return "", &conversations.PermanentError{Code: "credentials_invalid"}
	}
	sender := meta.Sender{Client: d.client, Channel: d.channel, AccountID: s.Connection.ExternalID, Token: s.Credentials[meta.FieldAccessToken],
		Metadata: conversations.EchoPrefix + r.MessageID.String(), HumanAgent: r.HumanAgent}
	r, _ = converted(ctx, d.channel, r, richtext.Plain)
	var id string
	switch {
	case len(r.Files) > 0 && d.files != nil:
		id, err = deliverFiles(ctx, d.files, r, metaFiles{sender: sender, to: r.ContactRef})
	case r.Options != nil:
		replies := make([]meta.QuickReply, len(r.Options.Items))
		for i, o := range r.Options.Items {
			replies[i] = meta.QuickReply{Payload: o.Payload, Title: o.Title}
		}
		id, err = sender.SendQuickReplies(ctx, r.ContactRef, r.Body, replies)
	default:
		id, err = sender.SendText(ctx, r.ContactRef, r.Body)
	}
	if err == nil {
		return id, nil
	}
	switch {
	case errors.Is(err, conversations.ErrPermanentDelivery):
		return "", err
	case errors.Is(err, meta.ErrBadRecipient):
		return "", &conversations.PermanentError{Code: "invalid_recipient"}
	case errors.Is(err, meta.ErrBadText):
		return "", &conversations.PermanentError{Code: "invalid_text"}
	case errors.Is(err, meta.ErrBadMedia):
		return "", &conversations.PermanentError{Code: "invalid_media"}
	case errors.Is(err, meta.ErrBadQuickReplies):
		return "", &conversations.PermanentError{Code: "invalid_options"}
	}
	e, ok := meta.AsError(err)
	if !ok {
		return "", err
	}
	switch e.Class {
	case meta.ClassRetry:
		return "", err
	case meta.ClassUnknown:
		return "", fmt.Errorf("%s: %w", d.channel, conversations.ErrDeliveryUnknown)
	case meta.ClassToken:
		if _, merr := d.integrations.MarkCredentialsInvalid(ctx, r.ConnectionID, s.Connection.CredentialsVersion); merr != nil {
			return "", merr
		}
	}
	return "", &conversations.PermanentError{Code: e.CodeString()}
}

var (
	_ conversations.CommentDeliverer = metaDeliverer{}
	_ conversations.CommentModerator = metaDeliverer{}
)

// sender is the Meta sender of the connection, with its credentials read in a short
// transaction of their own.
func (d metaDeliverer) sender(ctx context.Context, connection, message uuid.UUID) (meta.Sender, integrations.Sending, error) {
	s, err := d.integrations.SendingCredentials(ctx, connection)
	switch {
	case errors.Is(err, integrations.ErrNotFound):
		return meta.Sender{}, s, &conversations.PermanentError{Code: "connection_inactive"}
	case err != nil:
		return meta.Sender{}, s, err
	case s.Connection.CredentialsState == integrations.CredentialsInvalid:
		return meta.Sender{}, s, &conversations.PermanentError{Code: "credentials_invalid"}
	}
	sender := meta.Sender{Client: d.client, Channel: d.channel, AccountID: s.Connection.ExternalID, Token: s.Credentials[meta.FieldAccessToken]}
	if message != uuid.Nil {
		sender.Metadata = conversations.EchoPrefix + message.String()
	}
	return sender, s, nil
}

// DeliverComment answers a public comment (spec 0061): on the post, or by the one private
// message Meta allows, which returns its author's id in direct messages.
func (d metaDeliverer) DeliverComment(ctx context.Context, r conversations.DeliveryRequest) (string, string, error) {
	sender, s, err := d.sender(ctx, r.ConnectionID, r.MessageID)
	if err != nil {
		return "", "", err
	}
	r, _ = converted(ctx, d.channel, r, richtext.Plain)
	var id, recipient string
	if r.Comment.Private {
		id, recipient, err = sender.PrivateReply(ctx, r.Comment.Ref, r.Body)
	} else {
		id, err = sender.ReplyComment(ctx, r.Comment.Ref, r.Body)
	}
	if err == nil {
		return id, recipient, nil
	}
	return "", "", d.failure(ctx, r.ConnectionID, s, err)
}

// HideComment hides a comment on its post, or shows it again.
func (d metaDeliverer) HideComment(ctx context.Context, connection uuid.UUID, _, ref string, hidden bool) error {
	sender, s, err := d.sender(ctx, connection, uuid.Nil)
	if err != nil {
		return err
	}
	if err := sender.HideComment(ctx, ref, hidden); err != nil {
		return d.failure(ctx, connection, s, err)
	}
	return nil
}

// failure turns an error of Meta into what conversations understands.
func (d metaDeliverer) failure(ctx context.Context, connection uuid.UUID, s integrations.Sending, err error) error {
	switch {
	case errors.Is(err, conversations.ErrPermanentDelivery):
		return err
	case errors.Is(err, meta.ErrBadComment):
		return &conversations.PermanentError{Code: "invalid_comment"}
	case errors.Is(err, meta.ErrBadText):
		return &conversations.PermanentError{Code: "invalid_text"}
	}
	e, ok := meta.AsError(err)
	if !ok {
		return err
	}
	switch e.Class {
	case meta.ClassRetry:
		return err
	case meta.ClassUnknown:
		return fmt.Errorf("%s: %w", d.channel, conversations.ErrDeliveryUnknown)
	case meta.ClassToken:
		if _, merr := d.integrations.MarkCredentialsInvalid(ctx, connection, s.Connection.CredentialsVersion); merr != nil {
			return merr
		}
	}
	return &conversations.PermanentError{Code: e.CodeString()}
}

// metaFiles sends files to Messenger and Instagram, one message each; the text goes after them.
type metaFiles struct {
	sender meta.Sender
	to     string
}

// byLink: Instagram downloads the file from a shared link; Messenger takes it in the request.
func (m metaFiles) byLink() bool { return m.sender.Channel == meta.Instagram }

func (metaFiles) takesCaption(string) bool { return false }

func (metaFiles) captionFits(string) bool { return false }

func (m metaFiles) sendFile(ctx context.Context, f channels.OutboundFile, _ string) (string, error) {
	return m.sender.SendFile(ctx, m.to, f)
}

func (m metaFiles) sendText(ctx context.Context, text string) (string, error) {
	return m.sender.SendText(ctx, m.to, text)
}

// metaProfiles fills a new contact's name from Meta (spec 0051 §4): it reads the contact in
// a short transaction, asks Meta with none open and stores the name only if the contact
// still has none.
type metaProfiles struct {
	runner       *tx.Runner
	integrations *integrations.Module
	contacts     *contacts.Module
	client       *meta.Client
	logger       *slog.Logger
}

var _ metajobs.Profiles = metaProfiles{}

func newMetaProfiles(pool *pgxpool.Pool, logger *slog.Logger, integ *integrations.Module, con *contacts.Module, cfg config.Config) metaProfiles {
	return metaProfiles{runner: tx.NewRunner(pool, logger), integrations: integ, contacts: con, client: metaClient(cfg), logger: logger}
}

func (p metaProfiles) named(ctx context.Context, connection uuid.UUID, ref, name string) (bool, error) {
	has := false
	err := p.runner.WithTenant(ctx, func(ctx context.Context) error {
		res, err := p.contacts.ResolveByIdentity(ctx, contacts.ResolveInput{ConnectionID: connection, ExternalID: ref, ProfileName: name})
		if err != nil {
			return err
		}
		has = res.Contact.Name != nil && strings.TrimSpace(*res.Contact.Name) != ""
		return nil
	})
	return has, err
}

func (p metaProfiles) FillProfile(ctx context.Context, connection uuid.UUID, ref string) error {
	if has, err := p.named(ctx, connection, ref, ""); err != nil || has {
		return err
	}
	s, err := p.integrations.SendingCredentials(ctx, connection)
	switch {
	case errors.Is(err, integrations.ErrNotFound):
		return nil // the inbox is gone
	case err != nil:
		return err
	case !isMeta(s.Connection.Provider) || s.Connection.CredentialsState == integrations.CredentialsInvalid:
		return nil
	}
	sender := meta.Sender{Client: p.client, Channel: s.Connection.Provider, AccountID: s.Connection.ExternalID, Token: s.Credentials[meta.FieldAccessToken]}
	prof, err := sender.Profile(ctx, ref)
	if e, ok := meta.AsError(err); ok && e.Class != meta.ClassRetry {
		profileFetches(ctx, s.Connection.Provider, "unavailable")
		return nil // the person does not share it, or the token is gone: no retry helps
	} else if err != nil {
		profileFetches(ctx, s.Connection.Provider, "retry")
		return err
	}
	name := prof.Name
	if name == "" && prof.Username != "" {
		name = "@" + prof.Username
	}
	if name == "" {
		profileFetches(ctx, s.Connection.Provider, "empty")
		return nil
	}
	_, err = p.named(ctx, connection, ref, name)
	if err == nil {
		profileFetches(ctx, s.Connection.Provider, "ok")
	}
	return err
}

var profileFetchCount, _ = otel.Meter("github.com/Olmedo1996/omni/internal/bootstrap").Int64Counter("omni.meta.profile.fetch",
	metric.WithDescription("Readings of a Messenger or Instagram contact's name, by provider and result."))

func profileFetches(ctx context.Context, provider, result string) {
	profileFetchCount.Add(ctx, 1, metric.WithAttributes(attribute.String("provider", provider), attribute.String("result", result)))
}

// metaJobs is the inserter of the profile readings, nil when no Meta channel is on.
func metaJobs(cfg config.Config, c *jobs.Client) metajobs.Inserter {
	if c == nil || len(metaChannels(cfg)) == 0 {
		return nil
	}
	return c
}
