package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// withQuotes fills what the quotes of the messages show (spec 0055 §9), in the transaction of
// ctx: the quoted message's author and the start of its text, or a quote that is not
// available (omni does not have it, or it is in another conversation).
func (s *Service) withQuotes(ctx context.Context, list []domain.Message) error {
	var ids []uuid.UUID
	for _, m := range list {
		if m.ReplyToID != nil {
			ids = append(ids, *m.ReplyToID)
		}
	}
	byID := map[uuid.UUID]domain.Message{}
	if len(ids) > 0 {
		quoted, err := s.d.Messages.Quoted(ctx, ids)
		if err != nil {
			return err
		}
		for _, q := range quoted {
			byID[q.ID] = q
		}
	}
	for i := range list {
		list[i].Quote = quoteOf(list[i], byID)
	}
	return nil
}

func quoteOf(m domain.Message, byID map[uuid.UUID]domain.Message) *domain.Quote {
	if m.ReplyToID == nil {
		if m.ReplyToProviderID != nil {
			return &domain.Quote{}
		}
		return nil
	}
	q, ok := byID[*m.ReplyToID]
	if !ok || q.ConversationID != m.ConversationID || (m.Kind != domain.KindNote && q.Kind == domain.KindNote) {
		return &domain.Quote{}
	}
	id := q.ID
	return &domain.Quote{
		ID: &id, Available: true, SenderType: q.SenderType, SenderID: q.SenderID, SenderLabel: q.SenderLabel,
		Direction: q.Direction, ContentType: q.ContentType, Excerpt: domain.Excerpt(q.Body),
	}
}
