package isolation

import (
	"net/http/httptest"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	aijobs "github.com/Olmedo1996/omni/internal/modules/ai/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/ai/aitest"
	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
	attdomain "github.com/Olmedo1996/omni/internal/modules/attachments/domain"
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
	team := Ref(func(c Company) uuid.UUID { return c.TeamID })
	action := Ref(func(c Company) uuid.UUID { return c.AIActionID })
	conversation := Ref(func(c Company) uuid.UUID { return c.ConversationID })
	featureModels, featureRejections := map[string]Ref{}, map[string]Rejection{}
	for _, f := range []string{"rewrite", "summary", "reply", "copilot", "classify", "tone", "embedding", "transcription", "vision"} {
		featureModels["models."+f] = model
		switch f {
		case "embedding":
			featureModels["models."+f] = Ref(func(c Company) uuid.UUID { return c.AIEmbeddingModelID })
		case "transcription":
			featureModels["models."+f] = Ref(func(c Company) uuid.UUID { return c.AIAudioModelID })
		case "vision":
			featureModels["models."+f] = Ref(func(c Company) uuid.UUID { return c.AIVisionModelID })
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
			// Spec 0054: what the AI read from the files of a conversation, and the button.
			{ID: "listConversationReadings", Class: Tenant, PathIDs: map[string]Ref{"id": conversation}},
			{ID: "requestAttachmentReading", Class: Tenant, PathIDs: map[string]Ref{"id": Ref(func(c Company) uuid.UUID { return c.AudioID })},
				Body: func(Company) map[string]any { return map[string]any{"kind": "transcript"} }},
			{ID: "getAIAssistant", Class: Tenant},
			// A model of another company is like one that does not exist: an invalid field.
			{ID: "putAIAssistant", Class: Tenant, BodyIDs: map[string]Ref{"model_id": model, "actions.teams.allowed[].team_id": team},
				Body: func(c Company) map[string]any { return assistantBody(c) },
				Rejections: map[string]Rejection{"model_id": {Status: 422, Code: "validation_failed"},
					"actions.teams.allowed[].team_id": {Status: 422, Code: "validation_failed"}}},
			{ID: "testAIAssistant", Class: Tenant, BodyIDs: map[string]Ref{"assistant.model_id": model, "assistant.actions.teams.allowed[].team_id": team}, Body: func(c Company) map[string]any {
				return map[string]any{"assistant": assistantBody(c), "turns": []map[string]any{{"role": "customer", "text": "How do I pay? " + c.Mark}}, "request_id": id.New().String()}
			}, ReadOnly: "a test chat sends nothing and saves no settings; only its usage is recorded",
				Rejections: map[string]Rejection{"assistant.model_id": {Status: 422, Code: "ai_not_configured"},
					"assistant.actions.teams.allowed[].team_id": {Status: 422, Code: "validation_failed"}}},
			// Spec 0064 §4.3: the external actions of the assistant.
			{ID: "listAIExternalActions", Class: Tenant},
			{ID: "createAIExternalAction", Class: Tenant, Body: func(c Company) map[string]any { return externalBody(c, "new") }},
			{ID: "getAIExternalAction", Class: Tenant, PathIDs: map[string]Ref{"id": action}},
			{ID: "updateAIExternalAction", Class: Tenant, PathIDs: map[string]Ref{"id": action}, Body: func(c Company) map[string]any {
				b := externalBody(c, "changed")
				b["version"] = 1
				return b
			}},
			{ID: "deleteAIExternalAction", Class: Tenant, PathIDs: map[string]Ref{"id": action}},
			{ID: "testAIExternalAction", Class: Tenant, PathIDs: map[string]Ref{"id": action},
				Body:     func(Company) map[string]any { return map[string]any{"input": map[string]any{"order": "1"}} },
				ReadOnly: "the seeded secret cannot be opened, so the test fails before any call and records nothing"},
			{ID: "rotateAIExternalActionSecret", Class: Tenant, PathIDs: map[string]Ref{"id": action}},
		},
		Jobs: []Job{
			{Kind: "ai.purge_usage", Class: SystemJob}, {Kind: "ai.purge_copilot", Class: SystemJob},
			{Kind: "ai.assistant_reply", Class: TenantJob, NoEmail: true, Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
				return aijobs.AssistantArgs{Tenant: argsTenant, Conversation: object.AssistantConversationID, Seq: 1}
			}},
			// Spec 0058: a reading of another company's conversation finds nothing to read.
			{Kind: "ai.tone", Class: TenantJob, NoEmail: true, Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
				return aijobs.ToneArgs{Tenant: argsTenant, Conversation: object.AssistantConversationID, Seq: 1}
			}},
			// Spec 0064: capturing memories from another company's conversation saves nothing.
			{Kind: "ai.capture_memories", Class: TenantJob, NoEmail: true, Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
				return aijobs.MemoryArgs{Tenant: argsTenant, Conversation: object.ResolvedConversationID, Event: id.New()}
			}},
			{Kind: "ai.read_file", Class: TenantJob, NoEmail: true, Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
				return aijobs.ReadArgs{Tenant: argsTenant, Reading: object.ReadingID}
			}},
		},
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
	c.AIAudioModelID, c.AIVisionModelID = id.New(), id.New()
	e.Exec(`INSERT INTO ai_models (id, tenant_id, provider_id, model, purpose, price_per_minute, created_at, updated_at)
		VALUES ($1, $2, $3, 'fake-whisper', 'audio', 0.006, now(), now())`, c.AIAudioModelID, c.ID, c.AIProviderID)
	e.Exec(`INSERT INTO ai_models (id, tenant_id, provider_id, model, purpose, vision, input_price_per_mtok, created_at, updated_at)
		VALUES ($1, $2, $3, 'fake-vision', 'chat', true, 1, now(), now())`, c.AIVisionModelID, c.ID, c.AIProviderID)
	e.Exec(`INSERT INTO ai_settings (tenant_id, rewrite_model_id, summary_model_id, reply_model_id, transcription_model_id, daily_calls_per_user, updated_at)
		VALUES ($1, $2, $2, $2, $3, 0, now())`, c.ID, c.AIModelID, c.AIAudioModelID)
	// Two customer audios in the conversation (spec 0054): one nobody transcribed yet, for the
	// button, and one whose transcription waits, for the job.
	c.AudioID, c.ReadingID = id.New(), id.New()
	waiting := id.New()
	for _, a := range []uuid.UUID{c.AudioID, waiting} {
		audio := []byte("OggS audio of " + c.Mark + " " + a.String())
		fakeBucket().Put(attdomain.StorageKey(c.ID, a), "audio/ogg", audio)
		e.Exec(`INSERT INTO attachments (id, tenant_id, conversation_id, uploaded_by_type, kind, filename, content_type, size_bytes, status)
			VALUES ($1, $2, $3, 'provider', 'audio', $4, 'audio/ogg', $5, 'ready')`, a, c.ID, c.ConversationID, c.Mark+" nota.ogg", len(audio))
	}
	e.Exec(`INSERT INTO ai_readings (id, tenant_id, attachment_id, conversation_id, kind, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'transcript', 'pending', now(), now())`, c.ReadingID, c.ID, waiting, c.ConversationID)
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
	// The assistant (spec 0048): its settings and a conversation it attends.
	e.Exec(`INSERT INTO ai_assistants (tenant_id, enabled, name, guidelines, handoff_message, model_id, max_replies, updated_by, updated_at)
		VALUES ($1, true, $2, $3, 'A person will answer you.', $4, 5, $5, now())`, c.ID, c.Mark+" assistant", "Answer briefly. "+c.Mark, c.AIModelID, c.AdminID)
	c.AssistantConversationID = id.New()
	contact := id.New()
	e.Exec(`INSERT INTO contacts (id, tenant_id, name, created_by) VALUES ($1, $2, $3, $4)`, contact, c.ID, c.Mark+" asks the assistant", c.AdminID)
	e.Exec(`INSERT INTO conversations (id, tenant_id, number, inbox_id, contact_id, status, assistant_since, last_seq, last_incoming_seq)
		VALUES ($1, $2, 48, $3, $4, 'pending', now(), 1, 1)`, c.AssistantConversationID, c.ID, c.InboxID, contact)
	e.Exec(`INSERT INTO messages (id, tenant_id, conversation_id, seq, direction, kind, body, sender_type, client_message_id, delivery_status)
		VALUES ($1, $2, $3, 1, 'incoming', 'message', $4, 'contact', $5, 'none')`, id.New(), c.ID, c.AssistantConversationID, "Do you ship abroad? "+c.Mark, "iso-assistant-"+c.Mark)
	// Spec 0064 §4.3: an external action and a question waiting for the customer's yes. The
	// secret is not a sealed one, so no test call goes out.
	c.AIActionID = id.New()
	e.Exec(`INSERT INTO ai_actions (id, tenant_id, name, description, method, url, params, fields, secret_sealed, secret_key_id, created_by, updated_by)
		VALUES ($1, $2, $3, $4, 'GET', 'https://actions.example/orders/{{order}}', '[{"name":"order","type":"text","required":true}]', '{status}', '\x00', 1, $5, $5)`,
		c.AIActionID, c.ID, c.Mark+" order status", "Where is an order "+c.Mark, c.AdminID)
	e.Exec(`INSERT INTO ai_action_confirmations (id, tenant_id, conversation_id, action_id, input, asked_seq)
		VALUES ($1, $2, $3, $4, $5, 1)`, id.New(), c.ID, c.AssistantConversationID, c.AIActionID, `{"order":"`+c.Mark+`"}`)
}

func externalBody(c Company, name string) map[string]any {
	return map[string]any{"name": c.Mark + " " + name, "description": "Order status " + c.Mark, "method": "GET",
		"url": "https://actions.example/orders/{{order}}", "auth": map[string]any{"kind": "none"}, "headers": []any{},
		"params": []any{map[string]any{"name": "order", "type": "text", "required": true}}, "identity": "none", "body": "",
		"fields": []any{"status"}, "enabled": true}
}

func assistantBody(c Company) map[string]any {
	return map[string]any{"enabled": true, "name": c.Mark + " bot", "guidelines": "Be brief.", "guardrails": "", "handoff_message": "A person will answer.",
		"model_id": c.AIModelID, "max_replies": 5, "version": 1,
		// Spec 0064: a team it may hand over to, which must be of the company.
		"actions": map[string]any{"teams": map[string]any{"enabled": true, "allowed": []any{map[string]any{"when": "Sales"}}}}}
}
