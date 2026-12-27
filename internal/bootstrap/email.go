package bootstrap

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/Olmedo1996/omni/internal/platform/richtext"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/attachments"
	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/email"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/platform/config"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// emailNetwork is how omni reaches the mail servers of the installation (spec 0035).
func emailNetwork(cfg config.Config) email.Network {
	return email.Network{AllowPrivate: cfg.Email.AllowPrivateNetwork}
}

// wirePull registers the email reader in channels (spec 0035 §4): the poll job leases the
// due mailboxes and each pull job reads one. Without email nothing is read.
func wirePull(cfg config.Config, chn *channels.Module, integ *integrations.Module, jobs channels.JobInserter) error {
	if !cfg.Email.Enabled {
		return nil
	}
	if err := chn.RegisterPuller(email.Puller{Net: emailNetwork(cfg), Tokens: newEmailTokens(cfg, integ)}); err != nil {
		return err
	}
	chn.UsePull(pullSource{integrations: integ}, jobs, cfg.Email.PollInterval)
	return nil
}

// pullSource reads the decrypted settings of a mailbox for a pull, each call in a short
// transaction of its own (integrations), so the reading happens with none open.
type pullSource struct{ integrations *integrations.Module }

var _ channels.PullSource = pullSource{}

func (p pullSource) PullConnection(ctx context.Context, id uuid.UUID) (channels.PullConnection, error) {
	s, err := p.integrations.SendingCredentials(ctx, id)
	switch {
	case errors.Is(err, integrations.ErrNotFound):
		return channels.PullConnection{}, channels.ErrUnknownWebhook
	case err != nil:
		return channels.PullConnection{}, err
	case s.Connection.CredentialsState == integrations.CredentialsInvalid:
		// Refused before: nothing is read until someone types the password again.
		return channels.PullConnection{}, channels.ErrUnknownWebhook
	}
	return channels.PullConnection{
		Connection: channels.Connection{
			ID: s.Connection.ID, TenantID: s.Connection.TenantID, Provider: s.Connection.Provider, ExternalID: s.Connection.ExternalID,
		},
		Config: s.Connection.Config, Credentials: s.Credentials, CredentialsVersion: s.Connection.CredentialsVersion,
	}, nil
}

func (p pullSource) MarkCredentialsInvalid(ctx context.Context, id uuid.UUID, version int32) error {
	_, err := p.integrations.MarkCredentialsInvalid(ctx, id, version)
	return err
}

// emailDeliverer sends a reply of an email inbox by SMTP (spec 0035 §5): one mail with the
// text, the files attached and the thread headers of the contact's last mail. The
// Message-ID is the same on every try, so a retry after a lost answer reads as the same
// mail to the contact's client.
//
//   - refused login: the credentials are marked invalid and the message fails;
//   - a permanent SMTP answer (5xx): the message fails with its code;
//   - anything else (network, 4xx): retried.
type emailDeliverer struct {
	integrations *integrations.Module
	net          email.Network
	files        *attachments.Module // nil sends no files
	clock        func() time.Time
	tokens       email.Tokens // renews the token of an OAuth mailbox (spec 0044)
}

var _ conversations.Deliverer = emailDeliverer{}

func (d emailDeliverer) Deliver(ctx context.Context, r conversations.DeliveryRequest) (string, error) {
	if r.Template != nil {
		return "", &conversations.PermanentError{Code: "invalid_template"} // mail has no templates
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
	creds := s.Credentials
	if d.tokens != nil {
		creds, err = d.tokens.Fresh(ctx, r.ConnectionID, s.Connection.Config, s.Credentials)
		if errors.Is(err, email.ErrLoginFailed) {
			if _, merr := d.integrations.MarkCredentialsInvalid(ctx, r.ConnectionID, s.Connection.CredentialsVersion); merr != nil {
				return "", merr
			}
			return "", &conversations.PermanentError{Code: "credentials_invalid"}
		}
		if err != nil {
			return "", err
		}
	}
	box := email.FromAccount(s.Connection.Config, creds)
	id := email.MessageIDFor(r.MessageID.String(), box.Address)
	if sentBefore(r.Files) {
		return id, nil // the mail went out and only recording its files failed
	}
	out := d.outgoing(ctx, r, box, id)
	files, closeAll, err := d.openFiles(ctx, r.Files)
	defer closeAll()
	if err != nil {
		return "", err
	}
	out.Files = files
	err = d.net.Send(ctx, box.SMTP, out)
	if err == nil {
		return id, d.markFilesSent(ctx, r.Files, id)
	}
	var se *email.SendError
	switch {
	case errors.Is(err, email.ErrLoginFailed):
		// A failure to record it is retried: the next attempt is refused again and records it.
		if _, merr := d.integrations.MarkCredentialsInvalid(ctx, r.ConnectionID, s.Connection.CredentialsVersion); merr != nil {
			return "", merr
		}
		return "", &conversations.PermanentError{Code: "credentials_invalid"}
	case errors.Is(err, email.ErrPrivateNetwork):
		return "", &conversations.PermanentError{Code: "private_network"}
	case errors.As(err, &se) && se.Permanent:
		return "", &conversations.PermanentError{Code: "smtp_rejected"}
	}
	return "", err
}

// outgoing is the mail of a delivery: to the contact's address, the CC minus the mailbox
// and the contact, "Re:" the last subject, and the previous mail quoted when asked.
func (d emailDeliverer) outgoing(ctx context.Context, r conversations.DeliveryRequest, box email.Mailbox, id string) email.Outgoing {
	now := time.Now()
	if d.clock != nil {
		now = d.clock()
	}
	out := email.Outgoing{
		MessageID: id, FromAddress: box.Address, To: r.ContactRef, Text: r.Body, Locale: "es", Date: now,
	}
	if html, ok := converted(ctx, "email", r, richtext.HTML); ok {
		out.Text, out.HTMLText = richtext.Plain(r.Body), html.Body
	}
	e := r.Email
	if e == nil {
		return out
	}
	skip := map[string]bool{strings.ToLower(box.Address): true, strings.ToLower(r.ContactRef): true}
	out.Cc = without(e.Cc, skip)
	out.Bcc = without(e.Bcc, skip)
	out.Subject = e.Subject
	out.ListUnsubscribe, out.UnsubscribePage = e.ListUnsubscribe, e.UnsubscribePage
	out.FromName = e.Sender.Name
	if e.Sender.Locale != "" {
		out.Locale = e.Sender.Locale
	}
	if p := e.Parent; p != nil {
		out.InReplyTo = p.HeaderMessageID
		out.References = email.ThreadReferences(p.References, p.HeaderMessageID)
		if out.Subject == "" {
			out.Subject = email.ReplySubject(p.Subject)
		}
		if e.QuotePrevious && strings.TrimSpace(p.Body) != "" {
			out.Quote = &email.Quote{Date: p.At, FromName: p.FromName, FromAddress: p.FromAddress, Text: p.Body}
		}
	}
	return out
}

// without drops the addresses in skip and repeats, keeping the order.
func without(list []string, skip map[string]bool) []string {
	var out []string
	seen := map[string]bool{}
	for _, a := range list {
		k := strings.ToLower(strings.TrimSpace(a))
		if k == "" || skip[k] || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, a)
	}
	return out
}

// sentBefore reports whether the files of the message were sent by an earlier try.
func sentBefore(files []conversations.File) bool {
	for _, f := range files {
		if f.ProviderMessageID != "" {
			return true
		}
	}
	return false
}

// openFiles opens the files of a message in the bucket. close releases every one opened,
// also after an error.
func (d emailDeliverer) openFiles(ctx context.Context, list []conversations.File) ([]email.File, func(), error) {
	var bodies []io.Closer
	closeAll := func() {
		for _, b := range bodies {
			_ = b.Close()
		}
	}
	if len(list) == 0 || d.files == nil {
		return nil, closeAll, nil
	}
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return nil, closeAll, ptenancy.ErrNoTenant
	}
	out := make([]email.File, 0, len(list))
	for _, f := range list {
		a, obj, err := d.files.Read(ctx, tenant, f.ID)
		switch {
		case errors.Is(err, attachments.ErrNotFound), errors.Is(err, attachments.ErrNotReady):
			return nil, closeAll, &conversations.PermanentError{Code: "attachment_unavailable"}
		case err != nil:
			return nil, closeAll, err // the bucket is down: retried
		}
		bodies = append(bodies, obj.Body)
		out = append(out, email.File{Filename: a.Filename, MimeType: a.ContentType, Body: io.LimitReader(obj.Body, a.SizeBytes)})
	}
	return out, closeAll, nil
}

// markFilesSent records the mail's id on its files, so a retry does not send it again.
func (d emailDeliverer) markFilesSent(ctx context.Context, list []conversations.File, id string) error {
	if len(list) == 0 || d.files == nil {
		return nil
	}
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	for _, f := range list {
		if err := d.files.MarkSent(ctx, tenant, f.ID, id); err != nil {
			return err
		}
	}
	return nil
}
