package app

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

var (
	meter            = otel.Meter("github.com/Olmedo1996/omni/internal/modules/ai")
	callsMetric, _   = meter.Int64Counter("omni.ai.calls", metric.WithDescription("Calls to AI providers, by feature, provider kind and result."))
	tokensMetric, _  = meter.Int64Counter("omni.ai.tokens", metric.WithDescription("Tokens of AI calls, by feature and direction."))
	latencyMetric, _ = meter.Float64Histogram("omni.ai.latency", metric.WithUnit("s"), metric.WithDescription("Duration of AI calls."))
)

// MaxAnswerTokens bounds what a model writes for one action.
const MaxAnswerTokens = 2048

// reasonOf is the reason of a provider failure, "" for any other error.
func reasonOf(err error) string {
	var pe *domain.ProviderError
	if errors.As(err, &pe) {
		return pe.Reason
	}
	return ""
}

// call is one use of the AI: who asks, for what, and its idempotency key.
type call struct {
	Feature        domain.Feature
	TenantID       uuid.UUID
	UserID         *uuid.UUID
	RuleID         *uuid.UUID
	ConversationID *uuid.UUID
	IdempotencyKey string
	// SkipLimits skips the budget and the daily cap (the test of a model).
	SkipLimits bool
	// Model, when set, is the model of the call in place of the feature's (the assistant's
	// own model, spec 0048); the feature must still be on.
	Model *uuid.UUID
}

// plan is what a call needs, read in one transaction.
type plan struct {
	settings domain.Settings
	provider domain.Provider
	model    domain.Model
	target   Target
	loc      *time.Location
}

// prepare reads, in the transaction of ctx, the model of the feature and its provider, and
// checks that the company may spend: the feature is on, the month's budget is not used up and
// the person is under the daily cap.
func (s *Service) prepare(ctx context.Context, c call, modelID *uuid.UUID) (plan, error) {
	var p plan
	var err error
	if p.settings, err = s.d.Repo.Settings(ctx, c.TenantID); err != nil {
		return plan{}, err
	}
	if modelID == nil {
		if !p.settings.Enabled {
			return plan{}, domain.ErrDisabled
		}
		id, ok := p.settings.Models[c.Feature]
		if !ok && (c.Feature == domain.FeatureCopilot || c.Feature == domain.FeatureAssistant || c.Feature == domain.FeatureMemory) {
			id, ok = p.settings.Models[domain.FeatureReply]
		}
		if !ok && c.Feature == domain.FeatureTone {
			id, ok = toneModel(p.settings)
		}
		if c.Model != nil {
			id, ok = *c.Model, true
		}
		if !ok {
			return plan{}, domain.ErrNotConfigured
		}
		modelID = &id
	}
	if p.model, err = s.d.Repo.GetModel(ctx, *modelID); err != nil {
		if errors.Is(err, domain.ErrNotFound) && c.Feature != domain.FeatureTest {
			return plan{}, domain.ErrNotConfigured
		}
		return plan{}, err
	}
	var sealed *SealedKey
	if p.provider, sealed, err = s.d.Repo.GetProvider(ctx, p.model.ProviderID); err != nil {
		return plan{}, err
	}
	if p.loc, err = s.d.Tenants.TimeZoneTx(ctx, c.TenantID); err != nil {
		return plan{}, err
	}
	if !c.SkipLimits {
		now := s.d.Clock.Now()
		if p.settings.BudgetCents != nil {
			_, start := domain.Month(now, p.loc)
			spent, err := s.d.Repo.SpentSince(ctx, start)
			if err != nil {
				return plan{}, err
			}
			if spent >= *p.settings.BudgetCents*1_000_000 {
				return plan{}, domain.ErrBudgetReached
			}
		}
		if c.UserID != nil && p.settings.DailyCallsPerUser > 0 {
			n, err := s.d.Repo.CallsSince(ctx, *c.UserID, domain.DayStart(now, p.loc))
			if err != nil {
				return plan{}, err
			}
			if n >= int64(p.settings.DailyCallsPerUser) {
				return plan{}, domain.ErrDailyLimit
			}
		}
	}
	p.target, err = s.target(c.TenantID, p.provider, sealed, p.model.Model)
	return p, err
}

// run calls the provider outside any transaction, then records the call: its tokens and cost,
// or its failure without a cost, and the provider's last result. A failure of the provider is
// returned as a *domain.ProviderError.
func (s *Service) run(ctx context.Context, c call, p plan, input string, do func(ctx context.Context, t Target) (Answer, error)) (Answer, error) {
	start := s.d.Clock.Now()
	began := time.Now()
	ans, err := do(ctx, p.target)
	elapsed := time.Since(began)
	if errors.Is(err, context.Canceled) {
		return Answer{}, err
	}
	reason := reasonOf(err)
	if err != nil && reason == "" {
		return Answer{}, err
	}
	u := Usage{
		ID: s.d.IDs.New(), Feature: c.Feature, ProviderID: &p.provider.ID, ProviderName: p.provider.Name,
		ProviderKind: p.provider.Kind, Model: p.model.Model, UserID: c.UserID, RuleID: c.RuleID,
		ConversationID: c.ConversationID, Result: resultOf(reason), Duration: elapsed,
		IdempotencyKey: c.IdempotencyKey, CreatedAt: start,
	}
	switch {
	case reason == "" && p.model.Purpose == domain.PurposeAudio:
		// A transcription costs by the minute (spec 0054); input is the file's size there.
		u.AudioSeconds, u.Estimated = ans.AudioSeconds, !ans.Reported
		u.CostE8 = domain.AudioCostE8(u.AudioSeconds, p.model.MinutePriceMicros)
	case reason == "":
		u.InputTokens, u.OutputTokens = ans.InputTokens, ans.OutputTokens
		if !ans.Reported {
			u.InputTokens, u.OutputTokens, u.Estimated = domain.EstimateTokens(input), domain.EstimateTokens(ans.Text), true
		}
		u.CostE8 = domain.CostE8(u.InputTokens, u.OutputTokens, p.model.InputPriceMicros, p.model.OutputPriceMicros)
	}
	attrs := metric.WithAttributes(attribute.String("feature", string(c.Feature)), attribute.String("provider_kind", string(p.provider.Kind)), attribute.String("result", u.Result))
	callsMetric.Add(ctx, 1, attrs)
	latencyMetric.Record(ctx, elapsed.Seconds(), attrs)
	tokensMetric.Add(ctx, int64(u.InputTokens), metric.WithAttributes(attribute.String("feature", string(c.Feature)), attribute.String("direction", "input")))
	tokensMetric.Add(ctx, int64(u.OutputTokens), metric.WithAttributes(attribute.String("feature", string(c.Feature)), attribute.String("direction", "output")))
	s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "ai call",
		slog.String("tenant_id", c.TenantID.String()), slog.String("feature", string(c.Feature)),
		slog.String("provider_kind", string(p.provider.Kind)), slog.String("model", p.model.Model),
		slog.String("result", u.Result), slog.Duration("duration", elapsed))

	// The record outlives a cancelled request: the provider already charged for it.
	rctx := context.WithoutCancel(ctx)
	if err := s.d.Tx.WithTenant(rctx, func(ctx context.Context) error {
		if _, err := s.d.Repo.InsertUsage(ctx, c.TenantID, u); err != nil {
			return err
		}
		if reason != "" || p.provider.LastError != "" || p.provider.LastOKAt == nil || start.Sub(*p.provider.LastOKAt) > time.Hour {
			if err := s.d.Repo.MarkProvider(ctx, p.provider.ID, reason, start); err != nil && !errors.Is(err, domain.ErrNotFound) {
				return err
			}
		}
		if reason != "" || u.CostE8 == 0 || p.settings.BudgetCents == nil {
			return nil
		}
		return s.warn(ctx, c.TenantID, *p.settings.BudgetCents, p.loc)
	}); err != nil {
		return Answer{}, err
	}
	if reason != "" {
		return Answer{}, &domain.ProviderError{Reason: reason}
	}
	return ans, nil
}

// warn tells the company once a month when its spending crosses 80 % and 100 % of the budget.
func (s *Service) warn(ctx context.Context, tenant uuid.UUID, budgetCents int64, loc *time.Location) error {
	month, start := domain.Month(s.d.Clock.Now(), loc)
	spent, err := s.d.Repo.SpentSince(ctx, start)
	if err != nil {
		return err
	}
	budget := budgetCents * 1_000_000
	publish := false
	for _, level := range []int{80, 100} {
		if spent*100 < budget*int64(level) {
			continue
		}
		first, err := s.d.Repo.MarkWarned(ctx, tenant, level, month)
		if err != nil {
			return err
		}
		if first {
			publish = true
			s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "ai budget warning", slog.String("tenant_id", tenant.String()), slog.Int("level", level))
		}
	}
	if publish {
		return s.d.Publisher.UsageChanged(ctx)
	}
	return nil
}

// requestKey is the idempotency key of an agent's action: the request id the client sends,
// or a new one.
func (s *Service) requestKey(f domain.Feature, user uuid.UUID, requestID string) string {
	requestID = strings.TrimSpace(requestID)
	if requestID == "" || len(requestID) > 64 {
		requestID = s.d.IDs.New().String()
	}
	return string(f) + ":" + user.String() + ":" + requestID
}

// chatText joins the messages, to estimate tokens when the provider does not say.
func chatText(msgs []domain.Message) string {
	var b strings.Builder
	for _, m := range msgs {
		b.WriteString(m.Content)
		b.WriteByte('\n')
	}
	return b.String()
}

// Rewrite rewrites a draft of the agent in a conversation with one of the rewrite prompts.
func (s *Service) Rewrite(ctx context.Context, conversation uuid.UUID, text string, style domain.PromptKey, requestID string) (string, error) {
	text = strings.TrimSpace(text)
	var fields []domain.FieldError
	if text == "" || len([]rune(text)) > domain.MaxDraftChars {
		fields = append(fields, domain.FieldError{Field: "text", Code: "invalid"})
	}
	if !style.IsRewrite() {
		fields = append(fields, domain.FieldError{Field: "style", Code: "invalid"})
	}
	if len(fields) > 0 {
		return "", &domain.ValidationError{Fields: fields}
	}
	return s.agentAction(ctx, conversation, domain.FeatureRewrite, requestID, func(ctx context.Context, _ uuid.UUID) ([]domain.Message, error) {
		// Spec 0066: the draft reaches the model without its sensitive data.
		if err := s.redact(ctx, &text); err != nil {
			return nil, err
		}
		prompt, err := s.prompt(ctx, style)
		if err != nil {
			return nil, err
		}
		return domain.RewriteMessages(prompt, text), nil
	}, nil)
}

// Reply is a suggested reply and the pieces of the knowledge base it leaned on.
type Reply struct {
	Text    string
	Sources []Source
}

// SuggestReply writes the next reply the agent could send, with what the knowledge base says
// about the customer's last question (spec 0041). The base is searched outside any
// transaction; when it cannot be searched, the reply is written without it.
func (s *Service) SuggestReply(ctx context.Context, conversation uuid.UUID, requestID string) (Reply, error) {
	var question string
	var sources []Source
	text, err := s.agentAction(ctx, conversation, domain.FeatureReply, requestID,
		func(ctx context.Context, id uuid.UUID) ([]domain.Message, error) {
			t, err := s.transcript(ctx, id, domain.MaxContextMessages*2)
			if err != nil {
				return nil, err
			}
			question = domain.CustomerQuestion(t)
			return s.messagesOf(ctx, t, domain.PromptReply, false)
		},
		func(ctx context.Context, key string, msgs []domain.Message) []domain.Message {
			var snippets []domain.Snippet
			sources, snippets = s.retrieve(ctx, question, key)
			return domain.WithKnowledge(msgs, snippets)
		})
	if err != nil {
		return Reply{}, err
	}
	return Reply{Text: text, Sources: sources}, nil
}

// Summarize sums up the conversation for a teammate; internal notes count.
func (s *Service) Summarize(ctx context.Context, conversation uuid.UUID, requestID string) (string, error) {
	return s.agentAction(ctx, conversation, domain.FeatureSummary, requestID, func(ctx context.Context, id uuid.UUID) ([]domain.Message, error) {
		return s.conversationMessages(ctx, id, domain.PromptSummary, true)
	}, nil)
}

func (s *Service) conversationMessages(ctx context.Context, id uuid.UUID, key domain.PromptKey, withNotes bool) ([]domain.Message, error) {
	t, err := s.transcript(ctx, id, domain.MaxContextMessages*2)
	if err != nil {
		return nil, err
	}
	return s.messagesOf(ctx, t, key, withNotes)
}

func (s *Service) messagesOf(ctx context.Context, t domain.Transcript, key domain.PromptKey, withNotes bool) ([]domain.Message, error) {
	if strings.TrimSpace(domain.Render(domain.Transcript{Lines: t.Lines}, withNotes)) == "" {
		return nil, &domain.ValidationError{Fields: []domain.FieldError{{Field: "conversation", Code: "empty"}}}
	}
	prompt, err := s.prompt(ctx, key)
	if err != nil {
		return nil, err
	}
	return domain.ConversationMessages(prompt, t, withNotes), nil
}

// agentAction runs one action of a person who may write in the conversation. enrich, when
// set, adds to the request outside any transaction, before the call.
func (s *Service) agentAction(ctx context.Context, conversation uuid.UUID, f domain.Feature, requestID string,
	build func(ctx context.Context, conversation uuid.UUID) ([]domain.Message, error),
	enrich func(ctx context.Context, key string, msgs []domain.Message) []domain.Message) (string, error) {
	tenant, user, err := s.d.Conversations.Access(ctx, conversation)
	if err != nil {
		return "", err
	}
	c := call{Feature: f, TenantID: tenant, UserID: &user, ConversationID: &conversation, IdempotencyKey: s.requestKey(f, user, requestID)}
	var p plan
	var msgs []domain.Message
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		if p, err = s.prepare(ctx, c, nil); err != nil {
			return err
		}
		msgs, err = build(ctx, conversation)
		return err
	}); err != nil {
		return "", err
	}
	if enrich != nil {
		msgs = enrich(ptenancy.WithTenantID(ctx, tenant), c.IdempotencyKey, msgs)
	}
	ans, err := s.run(ctx, c, p, chatText(msgs), func(ctx context.Context, t Target) (Answer, error) {
		return s.d.LLM.Chat(ctx, t, msgs, MaxAnswerTokens)
	})
	if err != nil {
		return "", err
	}
	out := domain.CleanAnswer(ans.Text)
	if out == "" {
		return "", &domain.ProviderError{Reason: domain.ReasonBadResponse}
	}
	return out, nil
}

// TestModel makes a tiny call with a model, so the admin knows its name and key work. It
// counts as usage of the "test" feature, outside the budget and the daily cap.
func (s *Service) TestModel(ctx context.Context, id uuid.UUID) (TestResult, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return TestResult{}, err
	}
	c := call{Feature: domain.FeatureTest, TenantID: a.TenantID, UserID: &a.UserID, IdempotencyKey: s.requestKey(domain.FeatureTest, a.UserID, ""), SkipLimits: true}
	var p plan
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		p, err = s.prepare(ctx, c, &id)
		return err
	}); err != nil {
		return TestResult{}, err
	}
	const probe = "Reply with the word OK."
	_, err = s.run(ctx, c, p, probe, func(ctx context.Context, t Target) (Answer, error) {
		if p.model.Purpose == domain.PurposeEmbedding {
			return s.d.LLM.Embed(ctx, t, []string{probe})
		}
		return s.d.LLM.Chat(ctx, t, []domain.Message{{Role: "user", Content: probe}}, 16)
	})
	if reason := reasonOf(err); reason != "" {
		s.audit(ctx, a, "ai.model_tested", slog.String("model_id", id.String()), slog.String("result", reason))
		return TestResult{Reason: reason}, nil
	}
	if err != nil {
		return TestResult{}, err
	}
	s.audit(ctx, a, "ai.model_tested", slog.String("model_id", id.String()), slog.String("result", "ok"))
	return TestResult{OK: true}, nil
}

// MaxEmbedBatch is how many texts one embedding call takes.
const MaxEmbedBatch = 64

// Embed makes the embeddings of texts with the company's embedding model, for the knowledge
// base (spec 0041). It runs with the company of ctx and outside any transaction; the usage
// counts for the budget, with no person. key makes a retry count once. It returns the model,
// so the vectors are kept with it.
func (s *Service) Embed(ctx context.Context, key string, texts []string) ([][]float32, uuid.UUID, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return nil, uuid.Nil, ptenancy.ErrNoTenant
	}
	if len(texts) == 0 || len(texts) > MaxEmbedBatch {
		return nil, uuid.Nil, &domain.ValidationError{Fields: []domain.FieldError{{Field: "texts", Code: "count"}}}
	}
	c := call{Feature: domain.FeatureEmbedding, TenantID: tenant, IdempotencyKey: string(domain.FeatureEmbedding) + ":" + key}
	var p plan
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		p, err = s.prepare(ctx, c, nil)
		return err
	}); err != nil {
		return nil, uuid.Nil, err
	}
	ans, err := s.run(ctx, c, p, strings.Join(texts, "\n"), func(ctx context.Context, t Target) (Answer, error) {
		return s.d.LLM.Embed(ctx, t, texts)
	})
	if err != nil {
		return nil, uuid.Nil, err
	}
	return ans.Vectors, p.model.ID, nil
}

// EmbeddingModel is the embedding model the company chose, in the transaction of ctx; false
// when it chose none or turned the AI off.
func (s *Service) EmbeddingModel(ctx context.Context) (uuid.UUID, bool, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return uuid.Nil, false, ptenancy.ErrNoTenant
	}
	st, err := s.d.Repo.Settings(ctx, tenant)
	if err != nil {
		return uuid.Nil, false, err
	}
	id, ok := st.Models[domain.FeatureEmbedding]
	return id, ok && st.Enabled, nil
}

// Classify asks the classification model which of the company's tags and which priority fit
// the conversation, for a rule (spec 0040 §4). It runs with the company of ctx and no person:
// the usage counts for the budget, not for anybody's daily cap. key makes a retry count once.
func (s *Service) Classify(ctx context.Context, conversation, rule uuid.UUID, key string, tags []string) (domain.Classification, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return domain.Classification{}, ptenancy.ErrNoTenant
	}
	c := call{Feature: domain.FeatureClassify, TenantID: tenant, RuleID: &rule, ConversationID: &conversation, IdempotencyKey: string(domain.FeatureClassify) + ":rule:" + key}
	var p plan
	var msgs []domain.Message
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		if p, err = s.prepare(ctx, c, nil); err != nil {
			return err
		}
		t, err := s.transcript(ctx, conversation, domain.MaxContextMessages*2)
		if err != nil {
			return err
		}
		if strings.TrimSpace(domain.Render(domain.Transcript{Lines: t.Lines}, false)) == "" {
			return &domain.ValidationError{Fields: []domain.FieldError{{Field: "conversation", Code: "empty"}}}
		}
		prompt, err := s.prompt(ctx, domain.PromptClassify)
		if err != nil {
			return err
		}
		msgs = domain.ClassifyMessages(prompt, t, tags)
		return nil
	}); err != nil {
		return domain.Classification{}, err
	}
	ans, err := s.run(ctx, c, p, chatText(msgs), func(ctx context.Context, t Target) (Answer, error) {
		return s.d.LLM.Chat(ctx, t, msgs, classifyTokens)
	})
	if err != nil {
		return domain.Classification{}, err
	}
	return domain.ParseClassification(ans.Text, tags), nil
}

// classifyTokens bounds the answer of a classification: a small JSON object.
const classifyTokens = 200
