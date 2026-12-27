package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Olmedo1996/omni/internal/modules/conversations/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

func toComment(postRef string, postURL, parentRef *string, hidden bool, reply *uuid.UUID) domain.Comment {
	return domain.Comment{PostRef: postRef, PostURL: deref(postURL), ParentRef: deref(parentRef), Hidden: hidden, PrivateReplyID: reply}
}

// InsertComment implements app.MessageRepository (spec 0061).
func (Messages) InsertComment(ctx context.Context, messageID uuid.UUID, c domain.Comment) error {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	err = q.InsertMessageComment(ctx, sqlcgen.InsertMessageCommentParams{
		MessageID: messageID, TenantID: tenant, PostRef: c.PostRef, PostUrl: strPtr(c.PostURL), ParentRef: strPtr(c.ParentRef),
	})
	if err != nil {
		return fmt.Errorf("conversations: insert message comment: %w", err)
	}
	return nil
}

// CommentsFor implements app.MessageRepository.
func (Messages) CommentsFor(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]domain.Comment, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.MessageComments(ctx, sqlcgen.MessageCommentsParams{TenantID: tenant, Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("conversations: message comments: %w", err)
	}
	out := make(map[uuid.UUID]domain.Comment, len(rows))
	for _, r := range rows {
		out[r.MessageID] = toComment(r.PostRef, r.PostUrl, r.ParentRef, r.Hidden, r.PrivateReplyMessageID)
	}
	return out, nil
}

// LockComment implements app.MessageRepository.
func (Messages) LockComment(ctx context.Context, messageID uuid.UUID) (domain.Comment, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Comment{}, err
	}
	defer cancel()
	r, err := q.LockMessageComment(ctx, sqlcgen.LockMessageCommentParams{TenantID: tenant, MessageID: messageID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return domain.Comment{}, domain.ErrNotFound
	case err != nil:
		return domain.Comment{}, fmt.Errorf("conversations: lock message comment: %w", err)
	}
	return toComment(r.PostRef, r.PostUrl, r.ParentRef, r.Hidden, r.PrivateReplyMessageID), nil
}

// ClaimPrivateReply implements app.MessageRepository.
func (Messages) ClaimPrivateReply(ctx context.Context, comment, reply uuid.UUID) (bool, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return false, err
	}
	defer cancel()
	n, err := q.ClaimPrivateReply(ctx, sqlcgen.ClaimPrivateReplyParams{TenantID: tenant, MessageID: comment, ReplyID: &reply})
	if err != nil {
		return false, fmt.Errorf("conversations: claim private reply: %w", err)
	}
	return n == 1, nil
}

// SetCommentHidden implements app.MessageRepository.
func (Messages) SetCommentHidden(ctx context.Context, comment uuid.UUID, hidden bool) (bool, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return false, err
	}
	defer cancel()
	n, err := q.SetCommentHidden(ctx, sqlcgen.SetCommentHiddenParams{TenantID: tenant, MessageID: comment, Hidden: hidden})
	if err != nil {
		return false, fmt.Errorf("conversations: set comment hidden: %w", err)
	}
	return n == 1, nil
}
