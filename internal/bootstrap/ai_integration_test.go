//go:build integration

package bootstrap_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/ai/aitest"
	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/simulator"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type aiProvider struct {
	ID        string  `json:"id"`
	HasKey    bool    `json:"has_key"`
	KeyLast4  string  `json:"key_last4"`
	LastError *string `json:"last_error"`
	Version   int     `json:"version"`
}

type aiModel struct {
	ID       string   `json:"id"`
	Version  int      `json:"version"`
	Features []string `json:"features"`
}

type aiSummary struct {
	Enabled       bool    `json:"enabled"`
	SpentUSD      float64 `json:"spent_usd"`
	BudgetReached bool    `json:"budget_reached"`
	UsedToday     int     `json:"used_today"`
	Features      struct {
		Rewrite bool `json:"rewrite"`
		Summary bool `json:"summary"`
	} `json:"features"`
}

type aiText struct {
	Text string `json:"text"`
}

// aiEnv is a company with an admin, an agent of its inbox, a conversation of a contact called
// Ana López and the fake AI provider, plus another company.
type aiEnv struct {
	e                 *testkit.Env
	fake              *aitest.Fake
	url               string
	admin, ana, other *testkit.Client
	tenant            any
	conv              string
}

func newAIEnv(t *testing.T) *aiEnv {
	fake := aitest.New()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	e := testkit.New(t, func(c *config.Config) { c.AI = config.AI{AllowPrivateNetwork: true, Timeout: time.Second} })
	e.WithWorker()
	tenant, other := e.Company("Acme", nil), e.Company("Beta", nil)
	a := &aiEnv{e: e, fake: fake, url: srv.URL, tenant: tenant}
	a.admin = e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	a.ana = e.Login(mustUser(e, "ana@example.com", tenant, "agent"))
	a.other = e.Login(mustUser(e, "out@example.com", other, "admin"))
	a.admin.Activate(tenant)
	a.ana.Activate(tenant)
	a.other.Activate(other)

	path := connectSimulator(t, a.admin, "sim-ai")
	api := httptest.NewServer(e.Handler)
	t.Cleanup(api.Close)
	sender := &simulator.Sender{URL: api.URL + path, Secret: []byte(signingSecret)}
	_, err := sender.Send(context.Background(), []channels.InboundEvent{simulator.Message("ev-1", "ana-lopez", "pm-1", "Hola, mi pedido no llegó", time.Now().UTC())}, simulator.Plan{})
	require.NoError(t, err)
	waitFor(t, "conversation", func() bool { return e.Count(`SELECT count(*) FROM conversations WHERE tenant_id = $1`, tenant) == 1 })
	e.Exec(`UPDATE contacts SET name = 'Ana López', email = 'ana.lopez@example.com' WHERE tenant_id = $1`, tenant)
	conv := testkit.Decode[convList](t, a.admin.Do(http.MethodGet, "/api/v1/conversations", ""), http.StatusOK).Items[0]
	a.conv = conv.ID
	require.Equal(t, http.StatusOK, a.admin.Do(http.MethodPost, "/api/v1/inboxes/"+conv.InboxID+"/members",
		`{"user_ids":["`+a.ana.UserID.String()+`"]}`).Code)
	return a
}

func (a *aiEnv) action(c *testkit.Client, kind, body string) *httptest.ResponseRecorder {
	return c.Do(http.MethodPost, "/api/v1/conversations/"+a.conv+"/ai/"+kind, body)
}

func (a *aiEnv) settings(t *testing.T, body string) {
	t.Helper()
	require.Equal(t, http.StatusOK, a.admin.Do(http.MethodPut, "/api/v1/ai/settings", body).Code)
}

func (a *aiEnv) version(t *testing.T) string {
	t.Helper()
	s := testkit.Decode[struct {
		Version int `json:"version"`
	}](t, a.admin.Do(http.MethodGet, "/api/v1/ai/settings", ""), http.StatusOK)
	return strconv.Itoa(s.Version)
}

// TestAI_ProvidersUsageAndActions covers spec 0040 end to end with the fake provider: an admin
// connects it with a key that never comes back, prices a model and picks it per feature; an
// agent rewrites, gets a suggested reply and a summary, each call is recorded with its cost
// once, and only the summary reads internal notes.
func TestAI_ProvidersUsageAndActions(t *testing.T) {
	a := newAIEnv(t)
	require.Equal(t, http.StatusForbidden, a.ana.Do(http.MethodGet, "/api/v1/ai/providers", "").Code, "agents do not manage the AI")

	rec := a.admin.Do(http.MethodPost, "/api/v1/ai/providers",
		`{"kind":"openai_compatible","name":"Fake","base_url":"`+a.url+`/v1/","api_key":"`+aitest.Key+`"}`)
	p := testkit.Decode[aiProvider](t, rec, http.StatusCreated)
	require.True(t, p.HasKey)
	require.Equal(t, "0000", p.KeyLast4)
	require.NotContains(t, rec.Body.String(), aitest.Key)
	list := a.admin.Do(http.MethodGet, "/api/v1/ai/providers", "")
	require.NotContains(t, list.Body.String(), aitest.Key, "the key never comes back")
	require.Equal(t, "ai_provider_name_taken", testkit.Code(t, a.admin.Do(http.MethodPost, "/api/v1/ai/providers",
		`{"kind":"deepseek","name":"Fake","api_key":"sk-x"}`), http.StatusConflict))
	require.Equal(t, "validation_failed", testkit.Code(t, a.admin.Do(http.MethodPost, "/api/v1/ai/providers",
		`{"kind":"openai","name":"No key"}`), http.StatusUnprocessableEntity))

	test := testkit.Decode[struct {
		OK     bool     `json:"ok"`
		Models []string `json:"models"`
	}](t, a.admin.Do(http.MethodPost, "/api/v1/ai/providers/"+p.ID+"/test", ""), http.StatusOK)
	require.True(t, test.OK)
	require.Contains(t, test.Models, "fake-chat")
	require.Equal(t, 1, a.e.Count(`SELECT count(*) FROM ai_providers WHERE id = $1 AND last_ok_at IS NOT NULL`, p.ID))

	m := testkit.Decode[aiModel](t, a.admin.Do(http.MethodPost, "/api/v1/ai/models",
		`{"provider_id":"`+p.ID+`","model":"fake-chat","purpose":"chat","input_price_per_mtok":0.4,"output_price_per_mtok":1.6}`), http.StatusCreated)
	require.Equal(t, "ai_model_taken", testkit.Code(t, a.admin.Do(http.MethodPost, "/api/v1/ai/models",
		`{"provider_id":"`+p.ID+`","model":"fake-chat","purpose":"chat"}`), http.StatusConflict))

	// No model for the feature yet: the action says so.
	require.Equal(t, "ai_not_configured", testkit.Code(t, a.action(a.ana, "rewrite", `{"text":"hola","style":"friendly"}`), http.StatusUnprocessableEntity))
	sum := testkit.Decode[aiSummary](t, a.ana.Do(http.MethodGet, "/api/v1/ai/usage/summary", ""), http.StatusOK)
	require.False(t, sum.Features.Rewrite)

	a.settings(t, `{"enabled":true,"models":{"rewrite":"`+m.ID+`","summary":"`+m.ID+`","reply":"`+m.ID+`"},"monthly_budget_usd":null,"daily_calls_per_user":200,"version":0}`)
	require.Equal(t, "validation_failed", testkit.Code(t, a.admin.Do(http.MethodPut, "/api/v1/ai/settings",
		`{"enabled":true,"models":{"embedding":"`+m.ID+`"},"daily_calls_per_user":200,"version":1}`), http.StatusUnprocessableEntity), "a chat model makes no embeddings")
	require.Equal(t, "version_conflict", testkit.Code(t, a.admin.Do(http.MethodPut, "/api/v1/ai/settings",
		`{"enabled":true,"models":{},"daily_calls_per_user":200,"version":0}`), http.StatusConflict))
	models := testkit.Decode[struct{ Items []aiModel }](t, a.admin.Do(http.MethodGet, "/api/v1/ai/models", ""), http.StatusOK).Items
	require.ElementsMatch(t, []string{"rewrite", "summary", "reply"}, models[0].Features)

	// Rewrite: the same request id twice counts once.
	out := testkit.Decode[aiText](t, a.action(a.ana, "rewrite", `{"text":"hola, ya lo miro","style":"friendly","request_id":"r-1"}`), http.StatusOK)
	require.Equal(t, "Rewritten: hola, ya lo miro", out.Text)
	testkit.Decode[aiText](t, a.action(a.ana, "rewrite", `{"text":"hola, ya lo miro","style":"friendly","request_id":"r-1"}`), http.StatusOK)
	require.Equal(t, 1, a.e.Count(`SELECT count(*) FROM ai_usage WHERE tenant_id = $1 AND feature = 'rewrite'`, a.tenant))
	require.Equal(t, 1, a.e.Count(`SELECT count(*) FROM ai_usage WHERE feature = 'rewrite' AND user_id = $1 AND result = 'ok'
		AND cost_usd = (input_tokens * 0.4 + output_tokens * 1.6) / 1000000 AND cost_usd > 0 AND NOT estimated`, a.ana.UserID))
	require.Equal(t, "validation_failed", testkit.Code(t, a.action(a.ana, "rewrite", `{"text":" ","style":"friendly"}`), http.StatusUnprocessableEntity))

	// A note: the suggestion never reads it, the summary does. Contact data stays out.
	require.Equal(t, http.StatusCreated, a.admin.Do(http.MethodPost, "/api/v1/conversations/"+a.conv+"/messages",
		`{"kind":"note","body":"cliente VIP, no prometer fechas","client_message_id":"n-1"}`).Code)
	out = testkit.Decode[aiText](t, a.action(a.ana, "reply", `{}`), http.StatusOK)
	require.Equal(t, "Suggested reply", out.Text)
	sent := a.fake.LastUserText()
	require.Contains(t, sent, "Customer (Ana): Hola, mi pedido no llegó")
	require.NotContains(t, sent, "VIP")
	require.NotContains(t, sent, "ana.lopez@example.com")
	require.NotContains(t, sent, "López")
	out = testkit.Decode[aiText](t, a.action(a.ana, "summary", ``), http.StatusOK)
	require.Equal(t, "Summary: 2 lines", out.Text)
	require.Contains(t, a.fake.LastUserText(), "Internal note: cliente VIP")

	// Without token counts from the provider, they are estimated and marked.
	a.fake.WithoutUsage(true)
	testkit.Decode[aiText](t, a.action(a.ana, "rewrite", `{"text":"otra","style":"shorter"}`), http.StatusOK)
	a.fake.WithoutUsage(false)
	require.Equal(t, 1, a.e.Count(`SELECT count(*) FROM ai_usage WHERE estimated AND input_tokens > 0`))

	report := testkit.Decode[struct {
		Items []struct {
			Key   string  `json:"key"`
			Calls int     `json:"calls"`
			Cost  float64 `json:"cost_usd"`
		} `json:"items"`
		Total struct {
			Calls int `json:"calls"`
		} `json:"total"`
	}](t, a.admin.Do(http.MethodGet, "/api/v1/ai/usage?group=feature", ""), http.StatusOK)
	require.Equal(t, 4, report.Total.Calls, "the provider test lists models for free; the 4 actions are calls")
	require.Equal(t, http.StatusForbidden, a.ana.Do(http.MethodGet, "/api/v1/ai/usage", "").Code)
	sum = testkit.Decode[aiSummary](t, a.ana.Do(http.MethodGet, "/api/v1/ai/usage/summary", ""), http.StatusOK)
	require.True(t, sum.Features.Rewrite)
	require.Equal(t, 4, sum.UsedToday)
	require.Positive(t, sum.SpentUSD)
	require.Contains(t, a.e.Logs.String(), `"msg":"ai call"`)
	require.NotContains(t, a.e.Logs.String(), "mi pedido", "no prompt or answer in the logs")
	require.NotContains(t, a.e.Logs.String(), aitest.Key)

	// The other company sees nothing and cannot use the provider.
	require.Empty(t, testkit.Decode[struct{ Items []aiProvider }](t, a.other.Do(http.MethodGet, "/api/v1/ai/providers", ""), http.StatusOK).Items)
	require.Equal(t, http.StatusNotFound, a.other.Do(http.MethodPost, "/api/v1/ai/providers/"+p.ID+"/test", "").Code)
	require.Equal(t, http.StatusNotFound, a.action(a.other, "summary", `{}`).Code)
	require.Zero(t, testkit.Decode[aiSummary](t, a.other.Do(http.MethodGet, "/api/v1/ai/usage/summary", ""), http.StatusOK).SpentUSD)

	// Prompts: a company changes one and goes back to the original.
	require.Equal(t, http.StatusNoContent, a.admin.Do(http.MethodPut, "/api/v1/ai/prompts/friendly", `{"content":"You rewrite a draft, warmly."}`).Code)
	prompts := testkit.Decode[struct {
		Items []struct {
			Key    string `json:"key"`
			Custom bool   `json:"custom"`
		} `json:"items"`
	}](t, a.admin.Do(http.MethodGet, "/api/v1/ai/prompts", ""), http.StatusOK).Items
	require.Len(t, prompts, 10)
	require.True(t, prompts[2].Custom)
	require.Equal(t, http.StatusNoContent, a.admin.Do(http.MethodDelete, "/api/v1/ai/prompts/friendly", "").Code)
	require.Zero(t, a.e.Count(`SELECT count(*) FROM ai_prompts`))

	// Deleting the provider leaves the features without a model and keeps the history.
	require.Equal(t, http.StatusNoContent, a.admin.Do(http.MethodDelete, "/api/v1/ai/providers/"+p.ID, "").Code)
	require.Equal(t, "ai_not_configured", testkit.Code(t, a.action(a.ana, "reply", `{}`), http.StatusUnprocessableEntity))
	require.Equal(t, 4, a.e.Count(`SELECT count(*) FROM ai_usage WHERE provider_name = 'Fake'`))
}

// TestAI_LimitsAndProviderFailures covers the budget, the daily cap and the failures of the
// provider (spec 0040 §4): none of them charges anything, and the provider keeps the reason.
func TestAI_LimitsAndProviderFailures(t *testing.T) {
	a := newAIEnv(t)
	p := testkit.Decode[aiProvider](t, a.admin.Do(http.MethodPost, "/api/v1/ai/providers",
		`{"kind":"anthropic","name":"Claude fake","base_url":"`+a.url+`/anthropic/v1","api_key":"`+aitest.Key+`"}`), http.StatusCreated)
	m := testkit.Decode[aiModel](t, a.admin.Do(http.MethodPost, "/api/v1/ai/models",
		`{"provider_id":"`+p.ID+`","model":"fake","purpose":"chat","input_price_per_mtok":3,"output_price_per_mtok":15}`), http.StatusCreated)
	require.True(t, testkit.Decode[struct {
		OK bool `json:"ok"`
	}](t, a.admin.Do(http.MethodPost, "/api/v1/ai/models/"+m.ID+"/test", ""), http.StatusOK).OK)
	a.settings(t, `{"enabled":true,"models":{"rewrite":"`+m.ID+`","summary":"`+m.ID+`"},"monthly_budget_usd":1,"daily_calls_per_user":0,"version":0}`)

	// Anthropic answers too.
	require.Equal(t, "Rewritten: hola", testkit.Decode[aiText](t, a.action(a.ana, "rewrite", `{"text":"hola","style":"fix"}`), http.StatusOK).Text)

	// 85 cents spent: the next call crosses 80 % and warns once.
	a.e.Exec(`INSERT INTO ai_usage (id, tenant_id, created_at, feature, provider_name, provider_kind, model, cost_usd, result, idempotency_key)
		VALUES (gen_random_uuid(), $1, now(), 'summary', 'old', 'openai', 'm', 0.85, 'ok', 'seed-85')`, a.tenant)
	testkit.Decode[aiText](t, a.action(a.ana, "summary", `{}`), http.StatusOK)
	require.Equal(t, 1, a.e.Count(`SELECT count(*) FROM ai_settings WHERE warned_80_month IS NOT NULL AND warned_100_month IS NULL`))

	// The budget is used up: actions stop until it rises.
	a.e.Exec(`INSERT INTO ai_usage (id, tenant_id, created_at, feature, provider_name, provider_kind, model, cost_usd, result, idempotency_key)
		VALUES (gen_random_uuid(), $1, now(), 'summary', 'old', 'openai', 'm', 0.2, 'ok', 'seed-20')`, a.tenant)
	require.True(t, testkit.Decode[aiSummary](t, a.ana.Do(http.MethodGet, "/api/v1/ai/usage/summary", ""), http.StatusOK).BudgetReached)
	require.Equal(t, "ai_budget_reached", testkit.Code(t, a.action(a.ana, "summary", `{}`), http.StatusPaymentRequired))
	a.settings(t, `{"enabled":true,"models":{"rewrite":"`+m.ID+`","summary":"`+m.ID+`"},"monthly_budget_usd":50,"daily_calls_per_user":3,"version":`+a.version(t)+`}`)
	require.Equal(t, 1, a.e.Count(`SELECT count(*) FROM ai_settings WHERE warned_80_month IS NULL`), "a new budget warns again")

	// The daily cap counts the person's successful calls of today: 2 so far.
	testkit.Decode[aiText](t, a.action(a.ana, "rewrite", `{"text":"tres","style":"fix"}`), http.StatusOK)
	require.Equal(t, "ai_daily_limit", testkit.Code(t, a.action(a.ana, "rewrite", `{"text":"cuatro","style":"fix"}`), http.StatusTooManyRequests))
	testkit.Decode[aiText](t, a.action(a.admin, "rewrite", `{"text":"admin","style":"fix"}`), http.StatusOK)

	a.settings(t, `{"enabled":true,"models":{"rewrite":"`+m.ID+`","summary":"`+m.ID+`"},"monthly_budget_usd":null,"daily_calls_per_user":0,"version":`+a.version(t)+`}`)
	before := a.e.Count(`SELECT count(*) FROM ai_usage WHERE result = 'ok'`)
	reason := func(rec *httptest.ResponseRecorder) string {
		t.Helper()
		pr := testkit.Decode[struct {
			Code string            `json:"code"`
			Meta map[string]string `json:"meta"`
		}](t, rec, http.StatusFailedDependency)
		require.Equal(t, "ai_provider_error", pr.Code)
		return pr.Meta["reason"]
	}

	// A rejected key: the agent sees why and the provider keeps the error.
	require.Equal(t, http.StatusOK, a.admin.Do(http.MethodPatch, "/api/v1/ai/providers/"+p.ID, `{"api_key":"sk-wrong","version":1}`).Code)
	require.Equal(t, "invalid_key", reason(a.action(a.ana, "rewrite", `{"text":"x","style":"fix"}`)))
	pv := testkit.Decode[struct{ Items []aiProvider }](t, a.admin.Do(http.MethodGet, "/api/v1/ai/providers", ""), http.StatusOK).Items[0]
	require.Equal(t, "invalid_key", *pv.LastError)
	require.Equal(t, http.StatusOK, a.admin.Do(http.MethodPatch, "/api/v1/ai/providers/"+p.ID, `{"api_key":"`+aitest.Key+`","version":2}`).Code)
	require.Equal(t, "version_conflict", testkit.Code(t, a.admin.Do(http.MethodPatch, "/api/v1/ai/providers/"+p.ID, `{"name":"x","version":2}`), http.StatusConflict))

	a.fake.Fail(&aitest.Failure{Status: http.StatusTooManyRequests, Code: "insufficient_quota"})
	require.Equal(t, "quota", reason(a.action(a.ana, "rewrite", `{"text":"x","style":"fix"}`)))
	a.fake.Fail(nil)
	a.fake.Delay(3 * time.Second)
	require.Equal(t, "timeout", reason(a.action(a.ana, "rewrite", `{"text":"x","style":"fix"}`)))
	a.fake.Delay(0)
	require.Equal(t, before, a.e.Count(`SELECT count(*) FROM ai_usage WHERE result = 'ok'`))
	require.Equal(t, 3, a.e.Count(`SELECT count(*) FROM ai_usage WHERE result IN ('invalid_key', 'quota', 'timeout') AND cost_usd = 0`), "failures cost nothing")

	// Turned off: nothing runs.
	a.settings(t, `{"enabled":false,"models":{"rewrite":"`+m.ID+`"},"daily_calls_per_user":0,"version":`+a.version(t)+`}`)
	require.Equal(t, "ai_disabled", testkit.Code(t, a.action(a.ana, "rewrite", `{"text":"x","style":"fix"}`), http.StatusUnprocessableEntity))
}

// TestAI_ConcurrentRetriesCountOnce sends the same request id at once: the ledger keeps one row.
func TestAI_ConcurrentRetriesCountOnce(t *testing.T) {
	a := newAIEnv(t)
	p := testkit.Decode[aiProvider](t, a.admin.Do(http.MethodPost, "/api/v1/ai/providers",
		`{"kind":"openai_compatible","name":"Fake","base_url":"`+a.url+`/v1","api_key":"`+aitest.Key+`"}`), http.StatusCreated)
	m := testkit.Decode[aiModel](t, a.admin.Do(http.MethodPost, "/api/v1/ai/models",
		`{"provider_id":"`+p.ID+`","model":"fake-chat","purpose":"chat","input_price_per_mtok":1}`), http.StatusCreated)
	a.settings(t, `{"enabled":true,"models":{"rewrite":"`+m.ID+`"},"daily_calls_per_user":0,"version":0}`)
	var wg sync.WaitGroup
	codes := make([]int, 4)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = a.action(a.ana, "rewrite", `{"text":"hola","style":"fix","request_id":"same"}`).Code
		}()
	}
	wg.Wait()
	require.Equal(t, []int{200, 200, 200, 200}, codes)
	require.Equal(t, 1, a.e.Count(`SELECT count(*) FROM ai_usage WHERE feature = 'rewrite'`))
	require.Equal(t, 4, a.fake.Calls(), "each retry reached the provider; only the ledger dedupes")
}

// runAction is the result of one action of a rule's latest run in its history, or "" while
// the rule has no run yet (the evaluation job may not have run when the wait first looks).
func runAction(t *testing.T, w *automationWorld, rule string, index int) (result, reason string) {
	t.Helper()
	var raw []byte
	err := w.e.DB.Pool.QueryRow(context.Background(),
		`SELECT details FROM automation_runs WHERE tenant_id = $1 AND rule_id = $2 ORDER BY created_at DESC LIMIT 1`, w.tenant, rule).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ""
	}
	require.NoError(t, err)
	var details []struct {
		Result string `json:"result"`
		Reason string `json:"reason"`
	}
	require.NoError(t, json.Unmarshal(raw, &details))
	if len(details) <= index {
		return "", ""
	}
	return details[index].Result, details[index].Reason
}

// TestAI_ClassifyRule covers the ai_classify action of spec 0040: the rule records the step
// as queued, its job asks the AI outside the rule's transaction, adds only tags the company
// already uses (keeping the ones people set) and the priority, as the rule, and writes the
// result into the history; without a model the step is skipped with its reason.
func TestAI_ClassifyRule(t *testing.T) {
	fake := aitest.New()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	w := newAutomationWorld(t, func(c *config.Config) { c.AI = config.AI{AllowPrivateNetwork: true, Timeout: 2 * time.Second} })

	p := testkit.Decode[aiProvider](t, w.admin.Do(http.MethodPost, "/api/v1/ai/providers",
		`{"kind":"openai_compatible","name":"Fake","base_url":"`+srv.URL+`/v1","api_key":"`+aitest.Key+`"}`), http.StatusCreated)
	m := testkit.Decode[aiModel](t, w.admin.Do(http.MethodPost, "/api/v1/ai/models",
		`{"provider_id":"`+p.ID+`","model":"fake-chat","purpose":"chat","input_price_per_mtok":1,"output_price_per_mtok":2}`), http.StatusCreated)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/ai/settings",
		`{"enabled":true,"models":{"classify":"`+m.ID+`"},"monthly_budget_usd":null,"daily_calls_per_user":200,"version":0}`).Code)

	// The company already uses the tag "envios"; an agent tagged the first conversation "vip".
	first := w.write("cliente-1", "Hola")
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/conversations/"+first+"/tags", `{"tags":["envios","vip"]}`).Code)

	rule := w.rule(`{"name":"Clasificar","event":"message_received","conditions":{"match":"all","conditions":[{"field":"message.text","op":"contains_any","values":["pedido"]}]},"actions":[{"type":"ai_classify"}]}`)
	conv := w.write("cliente-1", "¿Dónde está mi pedido?")
	w.wait("classification applied", func() bool {
		r, _ := runAction(t, w, rule, 0)
		return r == "applied"
	})
	var tags []string
	var priority string
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(), `SELECT coalesce(array_agg(tag ORDER BY tag), '{}') FROM conversation_tags WHERE tenant_id = $1 AND conversation_id = $2`, w.tenant, conv).Scan(&tags))
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(), `SELECT priority FROM conversations WHERE tenant_id = $1 AND id = $2`, w.tenant, conv).Scan(&priority))
	require.Equal(t, conv, first, "the contact writes in the same conversation")
	assert.Equal(t, []string{"envios", "vip"}, tags, "the chosen tag is added, a tag the company does not use is dropped, and vip stays")
	assert.Equal(t, "high", priority)
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM ai_usage WHERE tenant_id = $1 AND feature = 'classify' AND rule_id = $2 AND user_id IS NULL AND result = 'ok'`, w.tenant, rule),
		"the call is the company's, with the rule and no person")
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1 AND conversation_id = $2 AND kind = 'automation_applied' AND actor_type = 'automation' AND actor_id = $3`, w.tenant, conv, rule),
		"the thread shows it as activity of the rule")

	// Without a model for classification the step is skipped, with its reason, and nothing changes.
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/ai/settings",
		`{"enabled":true,"models":{},"monthly_budget_usd":null,"daily_calls_per_user":200,"version":1}`).Code)
	other := w.write("cliente-2", "Mi pedido llegó roto")
	w.wait("classification skipped", func() bool {
		r, reason := runAction(t, w, rule, 0)
		return r == "skipped" && reason == "ai_not_configured"
	})
	assert.Equal(t, 0, w.e.Count(`SELECT count(*) FROM conversation_tags WHERE tenant_id = $1 AND conversation_id = $2`, w.tenant, other))
}
