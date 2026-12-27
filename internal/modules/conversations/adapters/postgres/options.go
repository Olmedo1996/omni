package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Olmedo1996/omni/internal/modules/conversations/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// InsertOptions implements app.MessageRepository (spec 0062).
func (Messages) InsertOptions(ctx context.Context, messageID uuid.UUID, o domain.Options) error {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	items, err := json.Marshal(o.Items)
	if err != nil {
		return fmt.Errorf("conversations: encode options: %w", err)
	}
	err = q.InsertMessageOptions(ctx, sqlcgen.InsertMessageOptionsParams{
		MessageID: messageID, TenantID: tenant, Items: items, ListButton: strPtr(o.ListButton),
	})
	if err != nil {
		return fmt.Errorf("conversations: insert message options: %w", err)
	}
	return nil
}

// OptionsFor implements app.MessageRepository: the options of those of the messages that
// have some.
func (Messages) OptionsFor(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]domain.Options, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.MessageOptions(ctx, sqlcgen.MessageOptionsParams{TenantID: tenant, Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("conversations: message options: %w", err)
	}
	out := make(map[uuid.UUID]domain.Options, len(rows))
	for _, r := range rows {
		o := domain.Options{ListButton: deref(r.ListButton), ChosenKey: r.ChosenKey, ChosenAt: r.ChosenAt}
		if err := json.Unmarshal(r.Items, &o.Items); err != nil {
			return nil, fmt.Errorf("conversations: decode options: %w", err)
		}
		out[r.MessageID] = o
	}
	return out, nil
}

// SetOptionsChosen implements app.MessageRepository.
func (Messages) SetOptionsChosen(ctx context.Context, messageID uuid.UUID, key string, at time.Time) error {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	if _, err := q.SetOptionsChosen(ctx, sqlcgen.SetOptionsChosenParams{TenantID: tenant, MessageID: messageID, ChosenKey: &key, ChosenAt: &at}); err != nil {
		return fmt.Errorf("conversations: set chosen option: %w", err)
	}
	return nil
}

// LastOutgoing implements app.MessageRepository: the last message sent to the contact in
// the conversation and when; domain.ErrNotFound when there is none.
func (Messages) LastOutgoing(ctx context.Context, conversation uuid.UUID) (uuid.UUID, time.Time, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return uuid.Nil, time.Time{}, err
	}
	defer cancel()
	r, err := q.LastOutgoingMessage(ctx, sqlcgen.LastOutgoingMessageParams{TenantID: tenant, ConversationID: conversation})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return uuid.Nil, time.Time{}, domain.ErrNotFound
	case err != nil:
		return uuid.Nil, time.Time{}, fmt.Errorf("conversations: last outgoing message: %w", err)
	}
	return r.ID, r.CreatedAt, nil
}
