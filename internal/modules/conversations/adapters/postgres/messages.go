package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Olmedo1996/omni/internal/modules/conversations/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/conversations/app"
	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// Messages is the messages repository. It has no state.
type Messages struct{}

var _ app.MessageRepository = Messages{}

func toMessage(m sqlcgen.Message) domain.Message {
	return domain.Message{
		ID: m.ID, ConversationID: m.ConversationID, Seq: m.Seq, Direction: domain.Direction(m.Direction),
		Kind: domain.MessageKind(m.Kind), Body: m.Body, SenderType: m.SenderType, SenderID: m.SenderID,
		ClientMessageID: m.ClientMessageID, ConnectionID: m.ConnectionID, ProviderMessageID: m.ProviderMessageID,
		Delivery: domain.Delivery(m.DeliveryStatus), FailureCode: m.FailureCode, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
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
	row, err := q.InsertMessage(ctx, sqlcgen.InsertMessageParams{
		ID: m.ID, TenantID: tenant, ConversationID: m.ConversationID, Seq: m.Seq, Direction: string(m.Direction),
		Kind: string(m.Kind), Body: m.Body, SenderType: m.SenderType, SenderID: m.SenderID,
		ClientMessageID: m.ClientMessageID, ConnectionID: m.ConnectionID, ProviderMessageID: m.ProviderMessageID,
		DeliveryStatus: string(m.Delivery), Now: m.CreatedAt,
	})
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
