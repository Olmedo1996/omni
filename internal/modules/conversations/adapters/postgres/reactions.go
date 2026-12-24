package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/conversations/app"
	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// Reactions is the reactions repository (spec 0045). It has no state.
type Reactions struct{}

var _ app.ReactionRepository = Reactions{}

func newReactionID() uuid.UUID {
	if id, err := uuid.NewV7(); err == nil {
		return id
	}
	return uuid.New()
}

func toReaction(r sqlcgen.MessageReaction) domain.Reaction {
	out := domain.Reaction{MessageID: r.MessageID, Actor: domain.ReactionActor(r.Actor), UserID: r.UserID, Emoji: r.Emoji, ReactedAt: r.ReactedAt}
	if r.Delivery != nil {
		out.Delivery = domain.ReactionDelivery(*r.Delivery)
	}
	if r.FailureCode != nil {
		out.FailureCode = *r.FailureCode
	}
	return out
}

func toBusiness(r sqlcgen.MessageReaction) app.BusinessReaction {
	out := app.BusinessReaction{ID: r.ID, MessageID: r.MessageID, Emoji: r.Emoji}
	if r.SentEmoji != nil {
		out.SentEmoji = *r.SentEmoji
	}
	if r.ProviderID != nil {
		out.ProviderID = *r.ProviderID
	}
	if r.Delivery != nil {
		out.Delivery = domain.ReactionDelivery(*r.Delivery)
	}
	if r.FailureCode != nil {
		out.FailureCode = *r.FailureCode
	}
	return out
}

// For implements app.ReactionRepository.
func (Reactions) For(ctx context.Context, messages []uuid.UUID) (map[uuid.UUID][]domain.Reaction, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.ReactionsForMessages(ctx, sqlcgen.ReactionsForMessagesParams{TenantID: tenant, MessageIds: messages})
	if err != nil {
		return nil, notFound(err, "list reactions")
	}
	out := make(map[uuid.UUID][]domain.Reaction, len(rows))
	for _, r := range rows {
		out[r.MessageID] = append(out[r.MessageID], toReaction(r))
	}
	return out, nil
}

// SetContact implements app.ReactionRepository.
func (Reactions) SetContact(ctx context.Context, message, conversation uuid.UUID, emoji string, at, now time.Time) (bool, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return false, err
	}
	defer cancel()
	n, err := q.SetContactReaction(ctx, sqlcgen.SetContactReactionParams{
		ID: newReactionID(), TenantID: tenant, MessageID: message, ConversationID: conversation, Emoji: emoji, ReactedAt: at, Now: now,
	})
	if err != nil {
		return false, notFound(err, "set contact reaction")
	}
	return n > 0, nil
}

// SetUser implements app.ReactionRepository.
func (Reactions) SetUser(ctx context.Context, message, conversation, user uuid.UUID, emoji string, now time.Time) (bool, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return false, err
	}
	defer cancel()
	var n int64
	if emoji == "" {
		n, err = q.DeleteUserReaction(ctx, sqlcgen.DeleteUserReactionParams{TenantID: tenant, MessageID: message, UserID: &user})
	} else {
		n, err = q.SetUserReaction(ctx, sqlcgen.SetUserReactionParams{
			ID: newReactionID(), TenantID: tenant, MessageID: message, ConversationID: conversation, UserID: &user, Emoji: emoji, Now: now,
		})
	}
	if err != nil {
		return false, notFound(err, "set user reaction")
	}
	return n > 0, nil
}

// SetBusiness implements app.ReactionRepository.
func (Reactions) SetBusiness(ctx context.Context, message, conversation, user uuid.UUID, emoji string, deliver bool, now time.Time) error {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	_, err = q.SetBusinessReaction(ctx, sqlcgen.SetBusinessReactionParams{
		ID: newReactionID(), TenantID: tenant, MessageID: message, ConversationID: conversation, UserID: &user, Emoji: emoji, Now: now, Deliver: deliver,
	})
	if err != nil {
		return notFound(err, "set business reaction")
	}
	return nil
}

// LockBusiness implements app.ReactionRepository.
func (Reactions) LockBusiness(ctx context.Context, message uuid.UUID) (app.BusinessReaction, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return app.BusinessReaction{}, err
	}
	defer cancel()
	r, err := q.LockBusinessReaction(ctx, sqlcgen.LockBusinessReactionParams{TenantID: tenant, MessageID: message})
	if err != nil {
		return app.BusinessReaction{}, notFound(err, "lock business reaction")
	}
	return toBusiness(r), nil
}

// MarkSent implements app.ReactionRepository.
func (Reactions) MarkSent(ctx context.Context, id uuid.UUID, sent, providerID string, now time.Time) (app.BusinessReaction, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return app.BusinessReaction{}, err
	}
	defer cancel()
	var pid *string
	if providerID != "" {
		pid = &providerID
	}
	r, err := q.MarkReactionSent(ctx, sqlcgen.MarkReactionSentParams{Sent: sent, ProviderID: pid, Now: now, TenantID: tenant, ID: id})
	if err != nil {
		return app.BusinessReaction{}, notFound(err, "mark reaction sent")
	}
	return toBusiness(r), nil
}

// MarkFailed implements app.ReactionRepository.
func (Reactions) MarkFailed(ctx context.Context, id uuid.UUID, code string, now time.Time) error {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	if err := q.MarkReactionFailed(ctx, sqlcgen.MarkReactionFailedParams{Code: &code, Now: now, TenantID: tenant, ID: id}); err != nil {
		return notFound(err, "mark reaction failed")
	}
	return nil
}

// ByProviderID implements app.ReactionRepository.
func (Reactions) ByProviderID(ctx context.Context, connection uuid.UUID, providerID string) (app.BusinessReaction, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return app.BusinessReaction{}, err
	}
	defer cancel()
	r, err := q.ReactionByProviderID(ctx, sqlcgen.ReactionByProviderIDParams{TenantID: tenant, ProviderID: &providerID, ConnectionID: &connection})
	if err != nil {
		return app.BusinessReaction{}, notFound(err, "reaction by provider id")
	}
	return toBusiness(r), nil
}
