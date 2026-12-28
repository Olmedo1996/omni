package app

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// CopilotRetention is how long the copilot chats are kept (spec 0041).
const CopilotRetention = 30 * 24 * time.Hour

// Copilot answers a question of the agent about a conversation, with what the knowledge base
// says about it (spec 0041). The question and the answer are kept for the person; a retry of
// the same request returns the answer it already got, without a new call.
func (s *Service) Copilot(ctx context.Context, conversation uuid.UUID, message, requestID string) (CopilotAnswer, error) {
	message = strings.TrimSpace(message)
	if message == "" || len([]rune(message)) > domain.MaxCopilotChars {
		return CopilotAnswer{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "message", Code: "invalid"}}}
	}
	tenant, user, err := s.d.Conversations.Access(ctx, conversation)
	if err != nil {
		return CopilotAnswer{}, err
	}
	c := call{Feature: domain.FeatureCopilot, TenantID: tenant, UserID: &user, ConversationID: &conversation, IdempotencyKey: s.requestKey(domain.FeatureCopilot, user, requestID)}
	var p plan
	var t domain.Transcript
	var history []domain.Turn
	var prompt string
	var profile domain.Profile
	var done *CopilotAnswer
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if a, err := s.d.Repo.CopilotAnswer(ctx, c.IdempotencyKey); err == nil {
			done = &a
			return nil
		} else if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		var err error
		if p, err = s.prepare(ctx, c, nil); err != nil {
			return err
		}
		// Spec 0066: the question reaches the model, and the history, without sensitive data.
		if err := s.redact(ctx, &message); err != nil {
			return err
		}
		if t, err = s.transcript(ctx, conversation, domain.MaxContextMessages*2); err != nil {
			return err
		}
		turns, err := s.d.Repo.CopilotTurns(ctx, conversation, user, domain.CopilotKeep)
		if err != nil {
			return err
		}
		for _, x := range turns {
			history = append(history, domain.Turn{Role: x.Role, Content: x.Content})
		}
		if prompt, err = s.prompt(ctx, domain.PromptCopilot); err != nil {
			return err
		}
		profile, err = s.profile(ctx, tenant, conversation)
		return err
	}); err != nil {
		return CopilotAnswer{}, err
	}
	if done != nil {
		return *done, nil
	}
	asked := s.d.Clock.Now()

	sources, snippets := s.retrieve(ptenancy.WithTenantID(ctx, tenant), domain.CopilotQuery(t, message), c.IdempotencyKey)
	msgs := domain.CopilotMessages(prompt, profile, t, snippets, history, message)
	ans, err := s.run(ctx, c, p, chatText(msgs), func(ctx context.Context, tg Target) (Answer, error) {
		return s.d.LLM.Chat(ctx, tg, msgs, MaxAnswerTokens)
	})
	if err != nil {
		return CopilotAnswer{}, err
	}
	text := domain.CleanAnswer(ans.Text)
	if text == "" {
		return CopilotAnswer{}, &domain.ProviderError{Reason: domain.ReasonBadResponse}
	}
	if r := []rune(text); len(r) > maxTurnChars {
		text = string(r[:maxTurnChars])
	}
	out := CopilotAnswer{Text: text, Sources: refs(sources)}
	answered := s.d.Clock.Now()
	if !answered.After(asked) {
		answered = asked.Add(time.Microsecond)
	}
	ex := CopilotExchange{
		QuestionID: s.d.IDs.New(), AnswerID: s.d.IDs.New(), ConversationID: conversation, UserID: user,
		Question: message, Answer: out, RequestKey: c.IdempotencyKey, AskedAt: asked, AnsweredAt: answered,
	}
	// The answer outlives a cancelled request: it was paid for.
	rctx := context.WithoutCancel(ctx)
	if err := s.d.Tx.WithTenant(rctx, func(ctx context.Context) error {
		saved, err := s.d.Repo.SaveCopilot(ctx, tenant, ex, domain.CopilotKeep)
		if err != nil || saved {
			return err
		}
		// A request that raced with itself keeps the first answer.
		out, err = s.d.Repo.CopilotAnswer(ctx, c.IdempotencyKey)
		return err
	}); err != nil {
		return CopilotAnswer{}, err
	}
	return out, nil
}

// maxTurnChars bounds a kept turn (the column takes 20 000).
const maxTurnChars = 20000

// retrieve searches the knowledge base for text; when it cannot be searched, the AI goes on
// without it.
func (s *Service) retrieve(ctx context.Context, text, key string) ([]Source, []domain.Snippet) {
	if s.d.Knowledge == nil || strings.TrimSpace(text) == "" {
		return nil, nil
	}
	found, err := s.d.Knowledge.Retrieve(ctx, text, key)
	if err != nil {
		if s.d.Logger != nil {
			s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "knowledge base not searched", slog.String("error", err.Error()))
		}
		return nil, nil
	}
	snippets := make([]domain.Snippet, len(found))
	for i, f := range found {
		snippets[i] = domain.Snippet{Title: f.Title, URL: f.URL, Content: f.Content}
	}
	return found, snippets
}

// refs are sources without their text, as they are kept and shown.
func refs(sources []Source) []Source {
	out := make([]Source, 0, len(sources))
	seen := map[uuid.UUID]bool{}
	for _, x := range sources {
		if seen[x.ID] {
			continue
		}
		seen[x.ID] = true
		out = append(out, Source{ID: x.ID, Kind: x.Kind, Title: x.Title, URL: x.URL})
	}
	return out
}

// CopilotHistory is the person's chat with the copilot about a conversation, oldest first.
func (s *Service) CopilotHistory(ctx context.Context, conversation uuid.UUID) ([]CopilotTurn, error) {
	_, user, err := s.d.Conversations.Access(ctx, conversation)
	if err != nil {
		return nil, err
	}
	var out []CopilotTurn
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.d.Repo.CopilotTurns(ctx, conversation, user, domain.CopilotKeep)
		return err
	})
	return out, err
}

// ClearCopilot starts a new chat: it forgets the person's turns about the conversation.
func (s *Service) ClearCopilot(ctx context.Context, conversation uuid.UUID) error {
	_, user, err := s.d.Conversations.Access(ctx, conversation)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		return s.d.Repo.ClearCopilot(ctx, conversation, user)
	})
}

// ProposeFAQ writes a FAQ from a resolved conversation for someone who manages the knowledge
// base (spec 0041). It saves nothing: the person reviews it and saves it as a FAQ.
func (s *Service) ProposeFAQ(ctx context.Context, conversation uuid.UUID, requestID string) (domain.FAQ, error) {
	if _, err := s.d.Auth.ManageKnowledge(ctx); err != nil {
		return domain.FAQ{}, err
	}
	text, err := s.agentAction(ctx, conversation, domain.FeatureCopilot, requestID, func(ctx context.Context, id uuid.UUID) ([]domain.Message, error) {
		t, err := s.transcript(ctx, id, domain.MaxContextMessages*2)
		if err != nil {
			return nil, err
		}
		if !t.Resolved {
			return nil, &domain.ValidationError{Fields: []domain.FieldError{{Field: "conversation", Code: "not_resolved"}}}
		}
		return s.messagesOf(ctx, t, domain.PromptFAQ, false)
	}, nil)
	if err != nil {
		return domain.FAQ{}, err
	}
	f, ok := domain.ParseFAQ(text)
	if !ok {
		return domain.FAQ{}, &domain.ProviderError{Reason: domain.ReasonBadResponse}
	}
	return f, nil
}

// PurgeCopilot deletes the copilot turns older than the retention of every company and returns
// how many (the daily job calls it).
func (s *Service) PurgeCopilot(ctx context.Context) (int64, error) {
	var tenants []uuid.UUID
	if err := s.d.Tx.WithoutTenant(ctx, "ai: list companies to purge copilot chats", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.TenantIDs(ctx)
		return err
	}); err != nil {
		return 0, err
	}
	before := s.d.Clock.Now().Add(-CopilotRetention)
	var total int64
	for _, t := range tenants {
		for {
			var n int64
			err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t), func(ctx context.Context) error {
				var err error
				n, err = s.d.Repo.PurgeCopilot(ctx, before, PurgeBatch)
				return err
			})
			total += n
			if err != nil {
				return total, err
			}
			if n < PurgeBatch {
				break
			}
		}
	}
	return total, nil
}
