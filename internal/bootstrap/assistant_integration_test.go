//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/ai/aitest"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type assistantWorld struct {
	*automationWorld
	fake *aitest.Fake
}

// newAssistantWorld is a company with a chat and an embedding model, a published FAQ about
// shipping with a link, the assistant on (at most maxReplies replies) and a rule that hands
// every new conversation to it.
func newAssistantWorld(t *testing.T, maxReplies string) *assistantWorld {
	t.Helper()
	fake := aitest.New()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	w := &assistantWorld{automationWorld: newAutomationWorld(t, func(c *config.Config) {
		c.AI = config.AI{AllowPrivateNetwork: true, ActionsAllowPrivateNetwork: true, Timeout: 5 * time.Second}
	}), fake: fake}
	p := testkit.Decode[aiProvider](t, w.admin.Do(http.MethodPost, "/api/v1/ai/providers",
		`{"kind":"openai_compatible","name":"Fake","base_url":"`+srv.URL+`/v1","api_key":"`+aitest.Key+`"}`), http.StatusCreated)
	chat := testkit.Decode[aiModel](t, w.admin.Do(http.MethodPost, "/api/v1/ai/models",
		`{"provider_id":"`+p.ID+`","model":"fake-chat","purpose":"chat","input_price_per_mtok":1,"output_price_per_mtok":2}`), http.StatusCreated)
	emb := testkit.Decode[aiModel](t, w.admin.Do(http.MethodPost, "/api/v1/ai/models",
		`{"provider_id":"`+p.ID+`","model":"fake-embedding","purpose":"embedding","input_price_per_mtok":0.02}`), http.StatusCreated)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/ai/settings",
		`{"enabled":true,"models":{"reply":"`+chat.ID+`","embedding":"`+emb.ID+`"},"monthly_budget_usd":null,"daily_calls_per_user":200,"version":0}`).Code)
	require.Equal(t, http.StatusCreated, w.admin.Do(http.MethodPost, "/api/v1/knowledge/sources",
		`{"kind":"faq","title":"¿Hacen envíos?","body":"Hacemos envíos a todo el país en 48 horas. Más información en https://acme.example/envios","publish":true}`).Code)
	w.wait("faq embedded", func() bool {
		return w.e.Count(`SELECT count(*) FROM knowledge_chunks WHERE tenant_id = $1 AND embedding IS NOT NULL`, w.tenant) == 1
	})
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/ai/assistant",
		`{"enabled":true,"name":"Lucía","guidelines":"Tuteá al cliente.","guardrails":"","handoff_message":"Te paso con una persona del equipo.","model_id":null,"max_replies":`+maxReplies+`,"version":0}`).Code)
	w.rule(`{"name":"Atender con IA","event":"conversation_created","conditions":{"match":"all","conditions":[]},"actions":[{"type":"ai_assist"}]}`)
	t.Cleanup(func() {
		if t.Failed() {
			t.Log(w.e.Logs.String())
		}
	})
	return w
}

func (w *assistantWorld) assistantMessages(conv string) []string {
	w.e.T.Helper()
	rows, err := w.e.DB.Pool.Query(context.Background(),
		`SELECT body FROM messages WHERE conversation_id = $1 AND sender_type = 'assistant' AND kind <> 'note' ORDER BY seq`, conv)
	require.NoError(w.e.T, err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var b string
		require.NoError(w.e.T, rows.Scan(&b))
		out = append(out, b)
	}
	return out
}

func (w *assistantWorld) attended(conv string) bool {
	return w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND assistant_since IS NOT NULL`, conv) == 1
}

func (w *assistantWorld) events(conv, kind string) int {
	return w.e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = $2`, conv, kind)
}

// TestAssistant_AnswersFromTheBaseAndHandsOver covers spec 0048 with the fake provider: a rule
// hands a new conversation to the assistant, which answers from the knowledge base as the
// conversation waits with nobody on it, keeps only the links of the base, and hands the
// conversation to the people (with its message and the reason on the timeline) when the
// customer asks for a person or it reaches its limit of replies.
func TestAssistant_AnswersFromTheBaseAndHandsOver(t *testing.T) {
	w := newAssistantWorld(t, "2")

	conv := w.write("cliente-1", "¿Hacen envíos a Córdoba?")
	w.wait("the assistant answers", func() bool { return len(w.assistantMessages(conv)) == 1 })
	got := w.assistantMessages(conv)[0]
	require.Contains(t, got, "Asistente: ¿Hacen envíos a Córdoba? (from ¿Hacen envíos?)")
	require.Contains(t, got, "https://acme.example/envios", "a link of the base stays")
	require.NotContains(t, got, "invented.example", "a link that is in no source is dropped")
	require.True(t, w.attended(conv))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND status = 'pending' AND assignee_id IS NULL`, conv))
	require.Equal(t, 1, w.events(conv, "assistant_started"))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM ai_usage WHERE tenant_id = $1 AND feature = 'assistant' AND result = 'ok'`, w.tenant))
	view := testkit.Decode[struct {
		Assistant *bool `json:"assistant"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv, ""), http.StatusOK)
	require.NotNil(t, view.Assistant)
	require.True(t, *view.Assistant)

	// The customer asks for a person: the handoff message goes out and the conversation
	// waits for the people in the queue, with the reason on the timeline.
	w.write("cliente-1", "Quiero hablar con un humano")
	w.wait("handed over", func() bool { return !w.attended(conv) })
	require.Equal(t, []string{got, "Te paso con una persona del equipo."}, w.assistantMessages(conv))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND status = 'open' AND assignee_id IS NULL`, conv))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'assistant_handoff' AND reason = 'asked_human'`, conv))

	// After the handoff the assistant stays quiet.
	w.write("cliente-1", "¿Hola?")
	time.Sleep(4 * time.Second)
	require.Len(t, w.assistantMessages(conv), 2)

	// The limit of replies: two answers, then the third question goes to the people.
	other := w.write("cliente-2", "¿Hacen envíos?")
	w.wait("first answer", func() bool { return len(w.assistantMessages(other)) == 1 })
	w.write("cliente-2", "¿Y a Rosario hacen envíos?")
	w.wait("second answer", func() bool { return len(w.assistantMessages(other)) == 2 })
	w.write("cliente-2", "¿Y a Mendoza hacen envíos?")
	w.wait("reply limit", func() bool { return !w.attended(other) })
	require.Equal(t, "Te paso con una persona del equipo.", w.assistantMessages(other)[2])
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'assistant_handoff' AND reason = 'reply_limit'`, other))

	// A question the base does not answer goes to the people at once.
	none := w.write("cliente-3", "¿Venden tarjetas de regalo?")
	// The rule hands the conversation to the assistant after the message lands, so "not
	// attended" alone also holds before it took it: wait for the handoff itself.
	w.wait("no answer", func() bool { return w.events(none, "assistant_handoff") > 0 })
	require.False(t, w.attended(none))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'assistant_handoff' AND reason = 'no_answer'`, none))

	// One more it still attends: the list filter shows only that one, and the report counts
	// the four attentions of today by how they ended (§9).
	still := w.write("cliente-4", "¿Hacen envíos?")
	w.wait("it attends", func() bool { return len(w.assistantMessages(still)) == 1 })
	list := testkit.Decode[struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/conversations?assistant=true", ""), http.StatusOK)
	require.Len(t, list.Items, 1)
	require.Equal(t, still, list.Items[0].ID)

	var zone string
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(), `SELECT time_zone FROM tenants WHERE id = $1`, w.tenant).Scan(&zone))
	loc, err := time.LoadLocation(zone)
	require.NoError(t, err)
	today := time.Now().In(loc).Format(time.DateOnly)
	type reason struct {
		Reason string `json:"reason"`
		Count  int64  `json:"count"`
	}
	rep := testkit.Decode[struct {
		Attended       int64    `json:"attended"`
		HandedOff      int64    `json:"handed_off"`
		Reasons        []reason `json:"reasons"`
		TakenOver      int64    `json:"taken_over"`
		WithoutHandoff int64    `json:"without_handoff"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/reports/assistant?from="+today+"&to="+today, ""), http.StatusOK)
	require.Equal(t, int64(4), rep.Attended)
	require.Equal(t, int64(3), rep.HandedOff)
	require.Equal(t, []reason{{"asked_human", 1}, {"no_answer", 1}, {"reply_limit", 1}}, rep.Reasons)
	require.Zero(t, rep.TakenOver)
	require.Equal(t, int64(1), rep.WithoutHandoff)
}

// TestAssistant_PeopleTakeOver covers what people do while the assistant attends: an agent's
// reply ends its attention and gives the conversation to that agent, also while the assistant
// waits on the provider (its reply is then dropped); "Detener" leaves the conversation in the
// queue; the test chat answers without sending anything; settings are only for admins.
func TestAssistant_PeopleTakeOver(t *testing.T) {
	w := newAssistantWorld(t, "5")
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPost, "/api/v1/inboxes/"+w.inbox+"/members", `{"user_ids":["`+w.admin.UserID.String()+`","`+w.ana.UserID.String()+`"]}`).Code)

	// An agent answers while the assistant waits on the provider: the agent keeps it.
	w.fake.Delay(3 * time.Second)
	conv := w.write("cliente-1", "¿Hacen envíos?")
	w.wait("the assistant attends", func() bool { return w.attended(conv) })
	w.wait("the assistant asks the provider", func() bool {
		return w.e.Count(`SELECT count(*) FROM river_job WHERE kind = 'ai.assistant_reply' AND state = 'running'`) == 1
	})
	require.Equal(t, http.StatusCreated, w.ana.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages",
		`{"kind":"message","body":"Hola, soy Ana. Sí, enviamos.","client_message_id":"ana-1"}`).Code)
	require.False(t, w.attended(conv))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND assignee_id = $2 AND status = 'open'`, conv, w.ana.UserID))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'assistant_stopped' AND reason = 'agent_replied'`, conv))
	w.wait("the reply job ends", func() bool {
		return w.e.Count(`SELECT count(*) FROM river_job WHERE kind = 'ai.assistant_reply' AND state NOT IN ('completed', 'cancelled', 'discarded')`) == 0
	})
	require.Empty(t, w.assistantMessages(conv), "the assistant does not answer over the agent")
	w.fake.Delay(0)

	// "Detener": the conversation stays in the queue; a second stop says it is not attended.
	stop := w.write("cliente-2", "Hola")
	w.wait("attended", func() bool { return w.attended(stop) })
	require.Equal(t, http.StatusOK, w.ana.Do(http.MethodPost, "/api/v1/conversations/"+stop+"/assistant/stop", "").Code)
	require.False(t, w.attended(stop))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND status = 'open' AND assignee_id IS NULL`, stop))
	require.Equal(t, "not_attended", testkit.Code(t, w.ana.Do(http.MethodPost, "/api/v1/conversations/"+stop+"/assistant/stop", ""), http.StatusConflict))

	// The test chat answers with the settings as typed, sends nothing and counts as usage.
	msgs := w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1`, w.tenant)
	test := testkit.Decode[struct {
		Action  string  `json:"action"`
		Text    string  `json:"text"`
		Reason  string  `json:"reason"`
		CostUSD float64 `json:"cost_usd"`
		Sources []struct {
			Title string `json:"title"`
		} `json:"sources"`
	}](t, w.admin.Do(http.MethodPost, "/api/v1/ai/assistant/test",
		`{"assistant":{"enabled":false,"name":"Prueba","guidelines":"","guardrails":"","handoff_message":"Ya te atienden.","model_id":null,"max_replies":5,"version":0},"turns":[{"role":"customer","text":"¿Hacen envíos?"}],"request_id":"t-1"}`), http.StatusOK)
	require.Equal(t, "reply", test.Action)
	require.True(t, strings.HasPrefix(test.Text, "Asistente: ¿Hacen envíos?"), test.Text)
	require.Len(t, test.Sources, 1)
	require.Positive(t, test.CostUSD)
	require.Equal(t, msgs, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1`, w.tenant))
	human := testkit.Decode[struct {
		Action, Reason string
	}](t, w.admin.Do(http.MethodPost, "/api/v1/ai/assistant/test",
		`{"assistant":{"enabled":true,"name":"Prueba","guidelines":"","guardrails":"","handoff_message":"Ya te atienden.","model_id":null,"max_replies":5,"version":0},"turns":[{"role":"customer","text":"Hola"},{"role":"assistant","text":"¿En qué te ayudo?"},{"role":"customer","text":"Pasame con una persona"}]}`), http.StatusOK)
	require.Equal(t, "handoff", human.Action)
	require.Equal(t, "asked_human", human.Reason)
	require.Equal(t, "validation_failed", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/ai/assistant/test",
		`{"assistant":{"enabled":true,"name":"Prueba","guidelines":"","guardrails":"","handoff_message":"x","model_id":null,"max_replies":5,"version":0},"turns":[{"role":"assistant","text":"Hola"}]}`), http.StatusUnprocessableEntity))

	// Only admins see or change the assistant; a stale version is a conflict.
	require.Equal(t, http.StatusForbidden, w.ana.Do(http.MethodGet, "/api/v1/ai/assistant", "").Code)
	require.Equal(t, "version_conflict", testkit.Code(t, w.admin.Do(http.MethodPut, "/api/v1/ai/assistant",
		`{"enabled":false,"name":"Lucía","guidelines":"","guardrails":"","handoff_message":"Ya te atienden.","model_id":null,"max_replies":5,"version":0}`), http.StatusConflict))

	// Off: the rule leaves new conversations in the queue and says why.
	cur := testkit.Decode[struct {
		Version int `json:"version"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/ai/assistant", ""), http.StatusOK)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/ai/assistant",
		`{"enabled":false,"name":"Lucía","guidelines":"","guardrails":"","handoff_message":"Ya te atienden.","model_id":null,"max_replies":5,"version":`+strconv.Itoa(cur.Version)+`}`).Code)
	off := w.write("cliente-3", "Hola")
	w.wait("rule ran", func() bool {
		return w.e.Count(`SELECT count(*) FROM automation_runs WHERE conversation_id = $1`, off) == 1
	})
	require.False(t, w.attended(off))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM automation_runs WHERE conversation_id = $1 AND details->0->>'reason' = 'ai_disabled'`, off))
}
