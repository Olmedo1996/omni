package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Olmedo1996/omni/internal/modules/conversations/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/conversations/app"
	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// InsertEmail implements app.MessageRepository (spec 0035).
func (Messages) InsertEmail(ctx context.Context, messageID uuid.UUID, e domain.MessageEmail) error {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	err = q.InsertMessageEmail(ctx, sqlcgen.InsertMessageEmailParams{
		MessageID: messageID, TenantID: tenant, Subject: e.Subject, FromAddress: e.FromAddress, FromName: e.FromName,
		ToAddresses: nonNil(e.To), CcAddresses: nonNil(e.Cc), BccAddresses: nonNil(e.Bcc),
		HeaderMessageID: strPtr(e.HeaderMessageID), InReplyTo: strPtr(e.InReplyTo), ReferenceIds: nonNil(e.References),
		SentAt: e.SentAt, AutoReply: e.AutoReply, Bounce: e.Bounce, QuotePrevious: e.QuotePrevious,
		Html: strPtr(e.HTML), HasRemoteImages: e.HasRemoteImages,
		ListUnsubscribe: strPtr(e.ListUnsubscribe), UnsubscribePage: strPtr(e.UnsubscribePage),
	})
	if err != nil {
		return fmt.Errorf("conversations: insert message email: %w", err)
	}
	return nil
}

// EmailsFor implements app.MessageRepository: the mail side of the messages that have one,
// without HTML.
func (Messages) EmailsFor(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]domain.MessageEmail, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.MessageEmails(ctx, sqlcgen.MessageEmailsParams{TenantID: tenant, Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("conversations: message emails: %w", err)
	}
	out := make(map[uuid.UUID]domain.MessageEmail, len(rows))
	for _, r := range rows {
		out[r.MessageID] = domain.MessageEmail{
			Subject: r.Subject, FromAddress: r.FromAddress, FromName: r.FromName, To: r.ToAddresses, Cc: r.CcAddresses, Bcc: r.BccAddresses,
			HeaderMessageID: deref(r.HeaderMessageID), InReplyTo: deref(r.InReplyTo), References: r.ReferenceIds, SentAt: r.SentAt,
			AutoReply: r.AutoReply, Bounce: r.Bounce, QuotePrevious: r.QuotePrevious, HasHTML: r.HasHtml, HasRemoteImages: r.HasRemoteImages,
			ListUnsubscribe: deref(r.ListUnsubscribe), UnsubscribePage: deref(r.UnsubscribePage),
		}
	}
	return out, nil
}

// EmailHTML implements app.MessageRepository: the sanitized HTML of a mail and the
// conversation it belongs to. domain.ErrNotFound without a mail side.
func (Messages) EmailHTML(ctx context.Context, messageID uuid.UUID) (uuid.UUID, string, bool, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return uuid.Nil, "", false, err
	}
	defer cancel()
	r, err := q.MessageEmailHTML(ctx, sqlcgen.MessageEmailHTMLParams{TenantID: tenant, MessageID: messageID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return uuid.Nil, "", false, domain.ErrNotFound
	case err != nil:
		return uuid.Nil, "", false, fmt.Errorf("conversations: message email html: %w", err)
	}
	return r.ConversationID, deref(r.Html), r.HasRemoteImages, nil
}

// LastIncomingEmail implements app.MessageRepository. domain.ErrNotFound when the contact
// never wrote by mail in the conversation.
func (Messages) LastIncomingEmail(ctx context.Context, conversation uuid.UUID) (app.ParentEmail, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return app.ParentEmail{}, err
	}
	defer cancel()
	r, err := q.LastIncomingEmail(ctx, sqlcgen.LastIncomingEmailParams{TenantID: tenant, ConversationID: conversation})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return app.ParentEmail{}, domain.ErrNotFound
	case err != nil:
		return app.ParentEmail{}, fmt.Errorf("conversations: last incoming email: %w", err)
	}
	return app.ParentEmail{
		Subject: r.Subject, FromAddress: r.FromAddress, FromName: r.FromName, Cc: r.CcAddresses,
		HeaderMessageID: deref(r.HeaderMessageID), References: r.ReferenceIds, Body: r.Body, At: r.CreatedAt,
	}, nil
}
