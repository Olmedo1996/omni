package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/csat/domain"
)

// WidgetSurvey is a survey as the visitor's web widget shows it inside the chat (spec 0079).
type WidgetSurvey struct {
	ID        uuid.UUID
	Open      bool
	ExpiresAt time.Time
	Response  *domain.Response
}

func (s *Service) widgetSurvey(sv domain.Survey) WidgetSurvey {
	return WidgetSurvey{ID: sv.ID, Open: sv.Open(s.now()), ExpiresAt: sv.ExpiresAt, Response: sv.Response}
}

// WidgetSurveys returns the surveys of a conversation by id, in the transaction of ctx: the
// widget already checked that the conversation is its visitor's. Ids of other conversations
// are left out.
func (s *Service) WidgetSurveys(ctx context.Context, conversation uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]WidgetSurvey, error) {
	out := map[uuid.UUID]WidgetSurvey{}
	if len(ids) == 0 {
		return out, nil
	}
	all, err := s.d.Repo.ConversationSurveys(ctx, conversation)
	if err != nil {
		return nil, err
	}
	want := map[uuid.UUID]bool{}
	for _, id := range ids {
		want[id] = true
	}
	for _, sv := range all {
		if want[sv.ID] {
			out[sv.ID] = s.widgetSurvey(sv)
		}
	}
	return out, nil
}

// AnswerInWidget stores the visitor's answer to a survey of the conversation from the card in
// the chat, in the transaction of ctx, as the public page would (§4). domain.ErrNotFound for a
// survey of another conversation; domain.ErrClosed once it closed.
func (s *Service) AnswerInWidget(ctx context.Context, conversation, survey uuid.UUID, a domain.Answer) (WidgetSurvey, error) {
	a, err := a.Normalize()
	if err != nil {
		return WidgetSurvey{}, err
	}
	all, err := s.d.Repo.ConversationSurveys(ctx, conversation)
	if err != nil {
		return WidgetSurvey{}, err
	}
	for _, sv := range all {
		if sv.ID != survey {
			continue
		}
		r, err := s.answer(ctx, sv, a)
		if err != nil {
			return WidgetSurvey{}, err
		}
		sv.Response = &r
		return s.widgetSurvey(sv), nil
	}
	return WidgetSurvey{}, domain.ErrNotFound
}
