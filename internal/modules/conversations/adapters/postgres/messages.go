package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Olmedo1996/omni/internal/modules/conversations/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/conversations/app"
	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// Messages is the messages repository. It has no state.
type Messages struct{}

var _ app.MessageRepository = Messages{}

func toMessage(m sqlcgen.Message) domain.Message {
	out := domain.Message{
		ID: m.ID, ConversationID: m.ConversationID, Seq: m.Seq, Direction: domain.Direction(m.Direction),
		Kind: domain.MessageKind(m.Kind), Body: m.Body, Format: domain.BodyFormat(m.Format), SenderType: m.SenderType, SenderID: m.SenderID,
		ClientMessageID: m.ClientMessageID, ConnectionID: m.ConnectionID, ProviderMessageID: m.ProviderMessageID,
		Delivery: domain.Delivery(m.DeliveryStatus), FailureCode: m.FailureCode, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
		ContentType: m.ContentType, TemplateName: m.TemplateName, TemplateLanguage: m.TemplateLanguage,
		PricingCategory: m.PricingCategory, MentionIDs: m.MentionIds, SenderLabel: m.SenderLabel,
		ReplyToID: m.ReplyToMessageID, ReplyToProviderID: m.ReplyToProviderID, Redactions: m.Redactions,
		EditVersion: m.EditVersion, EditedAt: m.EditedAt, DeletedAt: m.DeletedAt, DeletedBy: m.DeletedBy,
		DeletedByContact: m.DeletedByContact, CommentReply: m.CommentReply,
	}
	if m.ChosenOptionKey != nil && m.ChosenOptionTitle != nil {
		out.ChosenOption = &domain.ChosenOption{Key: *m.ChosenOptionKey, Title: *m.ChosenOptionTitle}
	}
	if m.Billable.Valid {
		b := m.Billable.Bool
		out.Billable = &b
	}
	if m.LocationLatitude.Valid && m.LocationLongitude.Valid {
		out.Location = &domain.Location{Latitude: m.LocationLatitude.Float64, Longitude: m.LocationLongitude.Float64}
		if m.LocationName != nil {
			out.Location.Name = *m.LocationName
		}
		if m.LocationAddress != nil {
			out.Location.Address = *m.LocationAddress
		}
	}
	if len(m.TemplateVariables) > 0 {
		_ = json.Unmarshal(m.TemplateVariables, &out.TemplateVariables) // the CHECK keeps it an object
	}
	return out
}

// AllocateSeq implements app.MessageRepository.
func (Messages) AllocateSeq(ctx context.Context, conversation uuid.UUID, incoming bool, now time.Time) (int64, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return 0, err
	}
	defer cancel()
	seq, err := q.AllocateSeq(ctx, sqlcgen.AllocateSeqParams{Incoming: incoming, Touch: true, Now: now, TenantID: tenant, ID: conversation})
	if err != nil {
		return 0, notFound(err, "allocate seq")
	}
	return seq, nil
}

// Insert implements app.MessageRepository.
func (Messages) Insert(ctx context.Context, m domain.Message) (domain.Message, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Message{}, err
	}
	defer cancel()
	content := m.ContentType
	if content == "" {
		content = domain.ContentText
	}
	var vars []byte
	if m.TemplateVariables != nil {
		if vars, err = json.Marshal(m.TemplateVariables); err != nil {
			return domain.Message{}, fmt.Errorf("conversations: encode template variables: %w", err)
		}
	}
	lat, lng, name, addr := locationParams(m.Location)
	p := sqlcgen.InsertMessageParams{
		ID: m.ID, TenantID: tenant, ConversationID: m.ConversationID, Seq: m.Seq, Direction: string(m.Direction),
		Kind: string(m.Kind), Body: m.Body, SenderType: m.SenderType, SenderID: m.SenderID,
		ClientMessageID: m.ClientMessageID, ConnectionID: m.ConnectionID, ProviderMessageID: m.ProviderMessageID,
		DeliveryStatus: string(m.Delivery), ContentType: content, TemplateName: m.TemplateName,
		TemplateLanguage: m.TemplateLanguage, TemplateVariables: vars, Now: m.CreatedAt,
		LocationLatitude: lat, LocationLongitude: lng, LocationName: name, LocationAddress: addr,
		MentionIds: m.MentionIDs, SenderLabel: m.SenderLabel, Format: string(m.Format.OrText()),
		ReplyToMessageID: m.ReplyToID, ReplyToProviderID: m.ReplyToProviderID, CommentReply: m.CommentReply,
		Redactions: nonNil(m.Redactions),
	}
	if c := m.ChosenOption; c != nil {
		p.ChosenOptionKey, p.ChosenOptionTitle = &c.Key, &c.Title
	}
	row, err := q.InsertMessage(ctx, p)
	if err != nil {
		return domain.Message{}, fmt.Errorf("conversations: insert message: %w", err)
	}
	return toMessage(row), nil
}

func one(row sqlcgen.Message, err error, what string) (domain.Message, error) {
	if err != nil {
		return domain.Message{}, notFound(err, what)
	}
	return toMessage(row), nil
}

// ByClientID implements app.MessageRepository.
func (Messages) ByClientID(ctx context.Context, conversation uuid.UUID, clientID string) (domain.Message, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Message{}, err
	}
	defer cancel()
	row, err := q.MessageByClientID(ctx, sqlcgen.MessageByClientIDParams{TenantID: tenant, ConversationID: conversation, ClientMessageID: &clientID})
	return one(row, err, "message by client id")
}

// ByProviderID implements app.MessageRepository.
func (Messages) ByProviderID(ctx context.Context, connection uuid.UUID, providerID string) (domain.Message, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Message{}, err
	}
	defer cancel()
	row, err := q.MessageByProviderID(ctx, sqlcgen.MessageByProviderIDParams{TenantID: tenant, ConnectionID: &connection, ProviderMessageID: &providerID})
	return one(row, err, "message by provider id")
}

// Get implements app.MessageRepository.
func (Messages) Get(ctx context.Context, id uuid.UUID) (domain.Message, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Message{}, err
	}
	defer cancel()
	row, err := q.GetMessage(ctx, sqlcgen.GetMessageParams{TenantID: tenant, ID: id})
	return one(row, err, "get message")
}

// List implements app.MessageRepository.
func (Messages) List(ctx context.Context, conversation uuid.UUID, before int64, limit int) ([]domain.Message, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.ListMessages(ctx, sqlcgen.ListMessagesParams{TenantID: tenant, ConversationID: conversation, Before: before,
		PageSize: int32(limit), //nolint:gosec // limit is bounded by domain.MaxPageSize
	})
	if err != nil {
		return nil, fmt.Errorf("conversations: list messages: %w", err)
	}
	out := make([]domain.Message, len(rows))
	for i, r := range rows {
		out[i] = toMessage(r)
	}
	return out, nil
}

// MarkDispatched implements app.MessageRepository.
func (Messages) MarkDispatched(ctx context.Context, id, connection uuid.UUID, providerID string, now time.Time) error {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	_, err = q.MarkDispatched(ctx, sqlcgen.MarkDispatchedParams{ProviderMessageID: &providerID, ConnectionID: &connection, Now: now, TenantID: tenant, ID: id})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("conversations: mark dispatched: %w", err)
	}
	return nil
}

// MarkFailed implements app.MessageRepository.
func (Messages) MarkFailed(ctx context.Context, id uuid.UUID, code string, now time.Time) error {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	if err := q.MarkFailed(ctx, sqlcgen.MarkFailedParams{FailureCode: &code, Now: now, TenantID: tenant, ID: id}); err != nil {
		return fmt.Errorf("conversations: mark failed: %w", err)
	}
	return nil
}

// Advance implements app.MessageRepository.
func (Messages) Advance(ctx context.Context, connection uuid.UUID, providerID string, to domain.Delivery, code string, now time.Time) (bool, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return false, err
	}
	defer cancel()
	var fc *string
	if code != "" {
		fc = &code
	}
	_, err = q.AdvanceDelivery(ctx, sqlcgen.AdvanceDeliveryParams{
		Status: string(to), FailureCode: fc, Now: now, TenantID: tenant, ConnectionID: &connection, ProviderMessageID: &providerID,
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("conversations: advance delivery: %w", err)
	}
	return true, nil
}

// AdvanceUpTo moves forward the messages sent to the contact up to a time (spec 0081).
func (Messages) AdvanceUpTo(ctx context.Context, connection, contact uuid.UUID, to domain.Delivery, since, upTo, now time.Time) ([]uuid.UUID, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	ids, err := q.AdvanceDeliveryUpTo(ctx, sqlcgen.AdvanceDeliveryUpToParams{
		Status: string(to), Now: now, TenantID: tenant, ConnectionID: &connection, ContactID: contact, Since: since, UpTo: upTo,
	})
	if err != nil {
		return nil, fmt.Errorf("conversations: advance delivery up to: %w", err)
	}
	return ids, nil
}

// SetPricing implements app.MessageRepository.
func (Messages) SetPricing(ctx context.Context, connection uuid.UUID, providerID, category string, billable *bool, now time.Time) error {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	var cat *string
	if category != "" {
		cat = &category
	}
	b := pgtype.Bool{}
	if billable != nil {
		b = pgtype.Bool{Bool: *billable, Valid: true}
	}
	if _, err := q.SetMessagePricing(ctx, sqlcgen.SetMessagePricingParams{
		PricingCategory: cat, Billable: b, Now: now, TenantID: tenant, ConnectionID: &connection, ProviderMessageID: &providerID,
	}); err != nil {
		return fmt.Errorf("conversations: set pricing: %w", err)
	}
	return nil
}

// MarkUnknown implements app.MessageRepository.
func (Messages) MarkUnknown(ctx context.Context, id uuid.UUID, now time.Time) error {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	if err := q.MarkUnknown(ctx, sqlcgen.MarkUnknownParams{Now: now, TenantID: tenant, ID: id}); err != nil {
		return fmt.Errorf("conversations: mark unknown: %w", err)
	}
	return nil
}

// ReplaceUnsupported implements app.MessageRepository.
func (Messages) ReplaceUnsupported(ctx context.Context, id uuid.UUID, body, contentType string, loc *domain.Location, now time.Time) (domain.Message, bool, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Message{}, false, err
	}
	defer cancel()
	lat, lng, name, addr := locationParams(loc)
	row, err := q.ReplaceUnsupported(ctx, sqlcgen.ReplaceUnsupportedParams{
		Body: body, ContentType: contentType, Now: now, TenantID: tenant, ID: id,
		LocationLatitude: lat, LocationLongitude: lng, LocationName: name, LocationAddress: addr,
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return domain.Message{}, false, nil
	case err != nil:
		return domain.Message{}, false, fmt.Errorf("conversations: replace unsupported: %w", err)
	}
	return toMessage(row), true, nil
}

// MarkDeleted implements app.MessageRepository.
func (Messages) MarkDeleted(ctx context.Context, id uuid.UUID, now time.Time) (domain.Message, bool, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Message{}, false, err
	}
	defer cancel()
	row, err := q.MarkDeleted(ctx, sqlcgen.MarkDeletedParams{Now: now, TenantID: tenant, ID: id})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return domain.Message{}, false, nil
	case err != nil:
		return domain.Message{}, false, fmt.Errorf("conversations: mark deleted: %w", err)
	}
	return toMessage(row), true, nil
}

// Lock implements app.MessageRepository.
func (Messages) Lock(ctx context.Context, id uuid.UUID) (domain.Message, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Message{}, err
	}
	defer cancel()
	row, err := q.LockMessage(ctx, sqlcgen.LockMessageParams{TenantID: tenant, ID: id})
	return one(row, err, "lock message")
}

// Edit implements app.MessageRepository.
func (Messages) Edit(ctx context.Context, id uuid.UUID, version int32, body string, format domain.BodyFormat, redactions []string, now time.Time) (domain.Message, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Message{}, err
	}
	defer cancel()
	row, err := q.EditMessage(ctx, sqlcgen.EditMessageParams{
		Body: body, Format: string(format.OrText()), Now: now, TenantID: tenant, ID: id, EditVersion: version,
		Redactions: nonNil(redactions),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Message{}, domain.ErrVersionConflict
	}
	return one(row, err, "edit message")
}

// DeleteContent implements app.MessageRepository.
func (Messages) DeleteContent(ctx context.Context, id uuid.UUID, by *uuid.UUID, now time.Time) (domain.Message, bool, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Message{}, false, err
	}
	defer cancel()
	row, err := q.DeleteMessageContent(ctx, sqlcgen.DeleteMessageContentParams{Now: now, DeletedBy: by, TenantID: tenant, ID: id})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return domain.Message{}, false, nil
	case err != nil:
		return domain.Message{}, false, fmt.Errorf("conversations: delete message: %w", err)
	}
	if err := q.DeleteMessageVersions(ctx, sqlcgen.DeleteMessageVersionsParams{TenantID: tenant, MessageID: id}); err != nil {
		return domain.Message{}, false, fmt.Errorf("conversations: delete message versions: %w", err)
	}
	return toMessage(row), true, nil
}

// Redact implements app.MessageRepository.
func (Messages) Redact(ctx context.Context, id uuid.UUID, body string, redactions []string, clearHTML bool, now time.Time) (domain.Message, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Message{}, err
	}
	defer cancel()
	row, err := q.RedactMessage(ctx, sqlcgen.RedactMessageParams{Body: body, Redactions: nonNil(redactions), Now: now, TenantID: tenant, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Message{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Message{}, fmt.Errorf("conversations: redact message: %w", err)
	}
	if err := q.DeleteMessageVersions(ctx, sqlcgen.DeleteMessageVersionsParams{TenantID: tenant, MessageID: id}); err != nil {
		return domain.Message{}, fmt.Errorf("conversations: delete message versions: %w", err)
	}
	if clearHTML {
		if err := q.ClearMessageEmailHTML(ctx, sqlcgen.ClearMessageEmailHTMLParams{TenantID: tenant, MessageID: id}); err != nil {
			return domain.Message{}, fmt.Errorf("conversations: clear mail html: %w", err)
		}
	}
	return toMessage(row), nil
}

// ReviewRows implements app.MessageRepository.
func (Messages) ReviewRows(ctx context.Context, after *uuid.UUID, limit int) (app.ReviewRows, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return app.ReviewRows{}, err
	}
	defer cancel()
	rows, err := q.ReviewMessages(ctx, sqlcgen.ReviewMessagesParams{TenantID: tenant, After: after, MaxRows: int32(min(limit, 10000))}) //nolint:gosec // bounded above
	if err != nil {
		return app.ReviewRows{}, fmt.Errorf("conversations: review messages: %w", err)
	}
	out := app.ReviewRows{Versions: map[uuid.UUID][]domain.Version{}, Emails: map[uuid.UUID]app.ReviewEmail{}}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		out.Messages = append(out.Messages, toMessage(r))
		ids[i] = r.ID
	}
	if len(ids) == 0 {
		return out, nil
	}
	versions, err := q.ReviewVersions(ctx, sqlcgen.ReviewVersionsParams{TenantID: tenant, MessageIds: ids})
	if err != nil {
		return app.ReviewRows{}, fmt.Errorf("conversations: review versions: %w", err)
	}
	for _, v := range versions {
		out.Versions[v.MessageID] = append(out.Versions[v.MessageID], domain.Version{ID: v.ID, Body: v.Body})
	}
	emails, err := q.ReviewEmails(ctx, sqlcgen.ReviewEmailsParams{TenantID: tenant, MessageIds: ids})
	if err != nil {
		return app.ReviewRows{}, fmt.Errorf("conversations: review mails: %w", err)
	}
	for _, e := range emails {
		out.Emails[e.MessageID] = app.ReviewEmail{Subject: e.Subject, HTML: e.Html}
	}
	return out, nil
}

// SetReviewed implements app.MessageRepository.
func (Messages) SetReviewed(ctx context.Context, id uuid.UUID, body string, redactions []string, now time.Time) (domain.Message, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Message{}, err
	}
	defer cancel()
	row, err := q.SetReviewedBody(ctx, sqlcgen.SetReviewedBodyParams{Body: body, Redactions: nonNil(redactions), Now: now, TenantID: tenant, ID: id})
	return one(row, err, "set reviewed message")
}

// SetReviewedVersion implements app.MessageRepository.
func (Messages) SetReviewedVersion(ctx context.Context, id uuid.UUID, body string) error {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	if err := q.SetReviewedVersion(ctx, sqlcgen.SetReviewedVersionParams{Body: body, TenantID: tenant, ID: id}); err != nil {
		return fmt.Errorf("conversations: set reviewed version: %w", err)
	}
	return nil
}

// SetReviewedEmail implements app.MessageRepository.
func (Messages) SetReviewedEmail(ctx context.Context, message uuid.UUID, subject string, html *string) error {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	if err := q.SetReviewedEmail(ctx, sqlcgen.SetReviewedEmailParams{Subject: subject, Html: html, TenantID: tenant, MessageID: message}); err != nil {
		return fmt.Errorf("conversations: set reviewed mail: %w", err)
	}
	return nil
}

// InsertVersion implements app.MessageRepository.
func (Messages) InsertVersion(ctx context.Context, message uuid.UUID, v domain.Version) error {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	err = q.InsertMessageVersion(ctx, sqlcgen.InsertMessageVersionParams{
		ID: v.ID, TenantID: tenant, MessageID: message, Body: v.Body, Format: string(v.Format.OrText()),
		Retracted: v.Retracted, Now: v.CreatedAt,
	})
	if err != nil {
		return fmt.Errorf("conversations: insert message version: %w", err)
	}
	return nil
}

// Versions implements app.MessageRepository.
func (Messages) Versions(ctx context.Context, message uuid.UUID, admin bool) ([]domain.Version, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.MessageVersions(ctx, sqlcgen.MessageVersionsParams{TenantID: tenant, MessageID: message, Admin: admin})
	if err != nil {
		return nil, fmt.Errorf("conversations: message versions: %w", err)
	}
	out := make([]domain.Version, len(rows))
	for i, r := range rows {
		out[i] = domain.Version{ID: r.ID, Body: r.Body, Format: domain.BodyFormat(r.Format), Retracted: r.Retracted, CreatedAt: r.CreatedAt}
	}
	return out, nil
}

// SetContentType implements app.MessageRepository.
func (Messages) SetContentType(ctx context.Context, id uuid.UUID, contentType string, now time.Time) error {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	if err := q.SetMessageContentType(ctx, sqlcgen.SetMessageContentTypeParams{ContentType: contentType, Now: now, TenantID: tenant, ID: id}); err != nil {
		return fmt.Errorf("conversations: set content type: %w", err)
	}
	return nil
}

// locationParams turns a location into its nullable columns (empty name or address: NULL).
func locationParams(l *domain.Location) (lat, lng pgtype.Float8, name, addr *string) {
	if l == nil {
		return lat, lng, nil, nil
	}
	lat = pgtype.Float8{Float64: l.Latitude, Valid: true}
	lng = pgtype.Float8{Float64: l.Longitude, Valid: true}
	if l.Name != "" {
		name = &l.Name
	}
	if l.Address != "" {
		addr = &l.Address
	}
	return lat, lng, name, addr
}

// LastIncoming implements app.MessageRepository.
func (Messages) LastIncoming(ctx context.Context, conversation uuid.UUID) (domain.Message, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Message{}, err
	}
	defer cancel()
	row, err := q.LastIncomingMessage(ctx, sqlcgen.LastIncomingMessageParams{TenantID: tenant, ConversationID: conversation})
	return one(row, err, "last incoming message")
}

// WaitEpisodes implements app.MessageRepository.
func (Messages) WaitEpisodes(ctx context.Context, conversation uuid.UUID) (noTeamReply, noCustomerReply int64, err error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer cancel()
	row, err := q.WaitEpisodes(ctx, sqlcgen.WaitEpisodesParams{TenantID: tenant, ConversationID: conversation})
	if err != nil {
		return 0, 0, fmt.Errorf("conversations: wait episodes: %w", err)
	}
	return row.NoTeamReply, row.NoCustomerReply, nil
}

// LastTeamMessageAt implements app.MessageRepository.
func (Messages) LastTeamMessageAt(ctx context.Context, conversation uuid.UUID) (*time.Time, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	t, err := q.LastTeamMessageAt(ctx, sqlcgen.LastTeamMessageAtParams{TenantID: tenant, ConversationID: conversation})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("conversations: last team message: %w", err)
	}
	return &t, nil
}

// Quoted implements app.MessageRepository.
func (Messages) Quoted(ctx context.Context, ids []uuid.UUID) ([]domain.Message, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.QuotedMessages(ctx, sqlcgen.QuotedMessagesParams{TenantID: tenant, Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("conversations: quoted messages: %w", err)
	}
	out := make([]domain.Message, len(rows))
	for i, r := range rows {
		out[i] = domain.Message{
			ID: r.ID, ConversationID: r.ConversationID, Kind: domain.MessageKind(r.Kind), Direction: domain.Direction(r.Direction),
			SenderType: r.SenderType, SenderID: r.SenderID, SenderLabel: r.SenderLabel, Body: r.Body, ContentType: r.ContentType,
		}
	}
	return out, nil
}
