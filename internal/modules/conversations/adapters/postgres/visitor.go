package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/conversations/app"
	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// Contact implements app.ContactRepository (spec 0028).
type Contact struct{}

var _ app.ContactRepository = Contact{}

// LatestForPair implements app.ContactRepository.
func (Contact) LatestForPair(ctx context.Context, inbox, contact uuid.UUID) (domain.Conversation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Conversation{}, err
	}
	defer cancel()
	row, err := q.LatestForPair(ctx, sqlcgen.LatestForPairParams{TenantID: tenant, InboxID: inbox, ContactID: contact})
	if err != nil {
		return domain.Conversation{}, notFound(err, "latest for pair")
	}
	return toDomain(row), nil
}

// ListForContact implements app.ContactRepository.
func (Contact) ListForContact(ctx context.Context, conversation uuid.UUID, before, after int64, limit int) ([]domain.Message, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.ListContactMessages(ctx, sqlcgen.ListContactMessagesParams{
		TenantID: tenant, ConversationID: conversation, Before: before, After: after,
		PageSize: int32(limit), //nolint:gosec // limit is bounded by domain.MaxPageSize
	})
	if err != nil {
		return nil, fmt.Errorf("conversations: list contact messages: %w", err)
	}
	out := make([]domain.Message, len(rows))
	for i, r := range rows {
		out[i] = toMessage(r)
	}
	return out, nil
}

// MarkOutgoingRead implements app.ContactRepository.
func (Contact) MarkOutgoingRead(ctx context.Context, conversation uuid.UUID, upTo int64, now time.Time) ([]domain.Message, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.MarkOutgoingRead(ctx, sqlcgen.MarkOutgoingReadParams{
		Now: now, TenantID: tenant, ConversationID: conversation, UpTo: upTo,
	})
	if err != nil {
		return nil, fmt.Errorf("conversations: mark outgoing read: %w", err)
	}
	out := make([]domain.Message, len(rows))
	for i, r := range rows {
		out[i] = domain.Message{ID: r.ID, ConversationID: conversation, Seq: r.Seq, Kind: domain.KindMessage, Delivery: domain.DeliveryRead}
	}
	return out, nil
}

// ActiveInboxConflicts implements app.ContactRepository (spec 0037).
func (Contact) ActiveInboxConflicts(ctx context.Context, a, b uuid.UUID) ([]uuid.UUID, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	ids, err := q.ActiveInboxConflicts(ctx, sqlcgen.ActiveInboxConflictsParams{TenantID: tenant, AID: a, BID: b})
	if err != nil {
		return nil, fmt.Errorf("conversations: active inbox conflicts: %w", err)
	}
	return ids, nil
}

// MoveContact implements app.ContactRepository (spec 0037): ids nil moves every conversation
// of from; otherwise only those of ids that are still on from.
func (Contact) MoveContact(ctx context.Context, from, to uuid.UUID, ids []uuid.UUID, now time.Time) ([]domain.Conversation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	var rows []sqlcgen.Conversation
	if ids == nil {
		rows, err = q.MoveContactConversations(ctx, sqlcgen.MoveContactConversationsParams{TenantID: tenant, FromID: from, ToID: to, Now: now})
	} else {
		rows, err = q.MoveContactConversationsByIDs(ctx, sqlcgen.MoveContactConversationsByIDsParams{TenantID: tenant, FromID: from, ToID: to, Ids: ids, Now: now})
	}
	if err != nil {
		return nil, fmt.Errorf("conversations: move contact: %w", err)
	}
	return toDomains(rows), nil
}

// MoveContactStartedSince implements app.ContactRepository (spec 0037).
func (Contact) MoveContactStartedSince(ctx context.Context, from, to uuid.UUID, inboxes []uuid.UUID, since, now time.Time) ([]domain.Conversation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.MoveContactConversationsStartedSince(ctx, sqlcgen.MoveContactConversationsStartedSinceParams{
		TenantID: tenant, FromID: from, ToID: to, InboxIds: inboxes, Since: since, Now: now,
	})
	if err != nil {
		return nil, fmt.Errorf("conversations: move contact since: %w", err)
	}
	return toDomains(rows), nil
}

func toDomains(rows []sqlcgen.Conversation) []domain.Conversation {
	out := make([]domain.Conversation, len(rows))
	for i, r := range rows {
		out[i] = toDomain(r)
	}
	return out
}
