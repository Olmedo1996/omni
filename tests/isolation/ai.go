package isolation

import (
	"net/http/httptest"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/ai/aitest"
	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

var (
	aiOnce sync.Once
	aiURL  string
)

// fakeAI starts, once per test binary, the fake AI provider every company points at.
func fakeAI() string {
	aiOnce.Do(func() { aiURL = httptest.NewServer(aitest.New()).URL + "/v1" })
	return aiURL
}

// configureAI lets the companies reach the fake provider on a local address (spec 0040).
func configureAI(c *config.Config) {
	c.AI = config.AI{AllowPrivateNetwork: true, Timeout: 10 * time.Second}
}

// aiModule registers the operations, job and tables of spec 0040 (the AI foundation).
func aiModule() Module {
	provider := Ref(func(c Company) uuid.UUID { return c.AIProviderID })
	model := Ref(func(c Company) uuid.UUID { return c.AIModelID })
	conversation := Ref(func(c Company) uuid.UUID { return c.ConversationID })
	featureModels, featureRejections := map[string]Ref{}, map[string]Rejection{}
	for _, f := range []string{"rewrite", "summary", "reply", "copilot", "classify", "embedding"} {
		featureModels["models."+f] = model
		if f == "embedding" {
			featureModels["models."+f] = Ref(func(c Company) uuid.UUID { return c.AIEmbeddingModelID })
		}
		featureRejections["models."+f] = Rejection{Status: 422, Code: "validation_failed"}
	}
	request := func(Company) map[string]any { return map[string]any{"request_id": id.New().String()} }
	return Module{
		Name: "ai",
		Seed: seedAI,
		Operations: []Operation{
			{ID: "listAIProviders", Class: Tenant},
			{ID: "createAIProvider", Class: Tenant, Body: func(c Company) map[string]any {
				return map[string]any{"kind": "openai_compatible", "name": c.Mark + " " + id.New().String()[24:], "base_url": fakeAI(), "api_key": aitest.Key}
			}},
			{ID: "updateAIProvider", Class: Tenant, PathIDs: map[string]Ref{"id": provider}, Body: func(c Company) map[string]any {
				return map[string]any{"version": 1, "name": c.Mark + " renamed"}
			}},
			{ID: "deleteAIProvider", Class: Tenant, PathIDs: map[string]Ref{"id": provider}},
			{ID: "testAIProvider", Class: Tenant, PathIDs: map[string]Ref{"id": provider}},
			{ID: "listAIModels", Class: Tenant},
			{ID: "createAIModel", Class: Tenant, BodyIDs: map[string]Ref{"provider_id": provider}, Body: func(c Company) map[string]any {
				return map[string]any{"provider_id": c.AIProviderID, "model": "m-" + id.New().String()[24:], "purpose": "chat", "input_price_per_mtok": 1}
			}, Rejections: map[string]Rejection{"provider_id": {Status: 422, Code: "validation_failed"}}},
			{ID: "updateAIModel", Class: Tenant, PathIDs: map[string]Ref{"id": model}, Body: func(Company) map[string]any {
				return map[string]any{"version": 1, "output_price_per_mtok": 2}
			}},
			{ID: "deleteAIModel", Class: Tenant, PathIDs: map[string]Ref{"id": model}},
			{ID: "testAIModel", Class: Tenant, PathIDs: map[string]Ref{"id": model}},
			{ID: "getAISettings", Class: Tenant},
			// A model of another company is like one that does not exist: an invalid field.
			{ID: "putAISettings", Class: Tenant, BodyIDs: featureModels, Body: func(c Company) map[string]any {
				return map[string]any{"enabled": true, "models": map[string]any{"rewrite": c.AIModelID}, "monthly_budget_usd": 10, "daily_calls_per_user": 0, "version": 1}
			}, Rejections: featureRejections},
			{ID: "listAIPrompts", Class: Tenant},
			{ID: "putAIPrompt", Class: Tenant, Plain: map[string]string{"key": "friendly"}, Body: func(c Company) map[string]any {
				return map[string]any{"content": "You rewrite a draft. " + c.Mark}
			}},
			{ID: "resetAIPrompt", Class: Tenant, Plain: map[string]string{"key": "fix"}},
			{ID: "getAIUsage", Class: Tenant, Plain: map[string]string{"group": "provider", "month": ""}},
			{ID: "getAIUsageSummary", Class: Tenant},
			{ID: "aiRewrite", Class: Tenant, PathIDs: map[string]Ref{"id": conversation}, Body: func(Company) map[string]any {
				return map[string]any{"text": "hola", "style": "friendly", "request_id": id.New().String()}
			}},
			{ID: "aiSuggestReply", Class: Tenant, PathIDs: map[string]Ref{"id": conversation}, Body: request},
			{ID: "aiSummarize", Class: Tenant, PathIDs: map[string]Ref{"id": conversation}, Body: request},
			{ID: "aiCopilotHistory", Class: Tenant, PathIDs: map[string]Ref{"id": conversation}},
			{ID: "aiCopilotAsk", Class: Tenant, PathIDs: map[string]Ref{"id": conversation}, Body: func(c Company) map[string]any {
				return map[string]any{"message": "What does the customer want? " + c.Mark, "request_id": id.New().String()}
			}},
			{ID: "aiCopilotClear", Class: Tenant, PathIDs: map[string]Ref{"id": conversation}},
			{ID: "aiProposeFAQ", Class: Tenant, PathIDs: map[string]Ref{"id": Ref(func(c Company) uuid.UUID { return c.ResolvedConversationID })}, Body: request},
		},
		Jobs: []Job{{Kind: "ai.purge_usage", Class: SystemJob}, {Kind: "ai.purge_copilot", Class: SystemJob}},
	}
}

// seedAI gives the company a provider with its key sealed, a chat model with prices that the
// writing features use, an embedding model, a changed prompt, one call of usage, a question
// of the administrator to the copilot with its answer, and a customer line in the resolved
// conversation (a FAQ is made from it).
func seedAI(e *testkit.Env, c *Company) {
	c.AIProviderID, c.AIModelID, c.AIEmbeddingModelID = id.New(), id.New(), id.New()
	key, keyID, err := e.Cfg.Keyring.Seal([]byte(aitest.Key), credcrypt.AAD(c.ID, c.AIProviderID, domain.KeyPurpose))
	if err != nil {
		e.T.Fatalf("seal the AI key: %v", err)
	}
	e.Exec(`INSERT INTO ai_providers (id, tenant_id, kind, name, base_url, key_ciphertext, key_key_id, key_last4, created_at, updated_at)
		VALUES ($1, $2, 'openai_compatible', $3, $4, $5, $6, '0000', now(), now())`, c.AIProviderID, c.ID, c.Mark+" provider", fakeAI(), key, keyID)
	e.Exec(`INSERT INTO ai_models (id, tenant_id, provider_id, model, purpose, input_price_per_mtok, output_price_per_mtok, created_at, updated_at)
		VALUES ($1, $2, $3, 'fake-chat', 'chat', 0.4, 1.6, now(), now())`, c.AIModelID, c.ID, c.AIProviderID)
	e.Exec(`INSERT INTO ai_models (id, tenant_id, provider_id, model, purpose, created_at, updated_at)
		VALUES ($1, $2, $3, 'fake-embedding', 'embedding', now(), now())`, c.AIEmbeddingModelID, c.ID, c.AIProviderID)
	e.Exec(`INSERT INTO ai_settings (tenant_id, rewrite_model_id, summary_model_id, reply_model_id, daily_calls_per_user, updated_at)
		VALUES ($1, $2, $2, $2, 0, now())`, c.ID, c.AIModelID)
	e.Exec(`INSERT INTO ai_prompts (tenant_id, key, content, updated_by, updated_at) VALUES ($1, 'fix', $2, $3, now())`,
		c.ID, "You rewrite a draft. "+c.Mark, c.AdminID)
	e.Exec(`INSERT INTO ai_usage (id, tenant_id, created_at, feature, provider_id, provider_name, provider_kind, model, user_id,
		conversation_id, input_tokens, output_tokens, cost_usd, result, idempotency_key)
		VALUES ($1, $2, now(), 'rewrite', $3, $4, 'openai_compatible', 'fake-chat', $5, $6, 10, 5, 0.000012, 'ok', $7)`,
		id.New(), c.ID, c.AIProviderID, c.Mark+" provider", c.AdminID, c.ConversationID, "seed-"+c.Mark)
	key2 := "copilot:seed-" + c.Mark
	e.Exec(`INSERT INTO copilot_turns (id, tenant_id, conversation_id, user_id, role, content, request_key, created_at)
		VALUES ($1, $2, $3, $4, 'user', $5, $6, now() - interval '1 minute')`, id.New(), c.ID, c.ConversationID, c.AdminID, "Question "+c.Mark, key2)
	e.Exec(`INSERT INTO copilot_turns (id, tenant_id, conversation_id, user_id, role, content, sources, request_key, created_at)
		VALUES ($1, $2, $3, $4, 'assistant', $5, $6, $7, now())`, id.New(), c.ID, c.ConversationID, c.AdminID, "Answer "+c.Mark,
		`[{"id":"`+id.New().String()+`","kind":"faq","title":"`+c.Mark+` faq"}]`, key2)
	e.Exec(`INSERT INTO messages (id, tenant_id, conversation_id, seq, direction, kind, body, sender_type, client_message_id, delivery_status)
		VALUES ($1, $2, $3, 1, 'incoming', 'message', $4, 'contact', $5, 'none')`, id.New(), c.ID, c.ResolvedConversationID, "How do I pay? "+c.Mark, "iso-ai-"+c.Mark)
	e.Exec(`UPDATE conversations SET last_seq = 1 WHERE id = $1`, c.ResolvedConversationID)
}
