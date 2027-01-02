//go:build integration

package bootstrap_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	aijobs "github.com/Olmedo1996/omni/internal/modules/ai/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/ai/aitest"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type toneConv struct {
	ID       string   `json:"id"`
	Priority string   `json:"priority"`
	Version  int      `json:"version"`
	Tags     []string `json:"tags"`
	Tone     *struct {
		Value  string `json:"value"`
		Urgent bool   `json:"urgent"`
		Reason string `json:"reason"`
	} `json:"tone"`
}

// TestAI_ReadsTone covers spec 0058 with the fake provider: nothing is read until the company
// turns it on; messages in a row cost one call; an upset customer is marked and the priority
// goes up once, with its event; a person who lowers it keeps theirs until the tone gets worse;
// the list filters the upset ones; another company sees nothing.
func TestAI_ReadsTone(t *testing.T) {
	old := aijobs.ToneDelay
	aijobs.ToneDelay = 500 * time.Millisecond
	t.Cleanup(func() { aijobs.ToneDelay = old })

	fake := aitest.New()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	w := newWhatsApp(t, func(c *config.Config) { c.AI = config.AI{AllowPrivateNetwork: true, Timeout: 2 * time.Second} })
	other := w.e.Company("Beta", nil)
	out := w.e.Login(mustUser(w.e, "tone-out@example.com", other, "admin"))
	out.Activate(other)

	p := testkit.Decode[aiProvider](t, w.admin.Do(http.MethodPost, "/api/v1/ai/providers",
		`{"kind":"openai_compatible","name":"Fake","base_url":"`+srv.URL+`/v1","api_key":"`+aitest.Key+`"}`), http.StatusCreated)
	m := testkit.Decode[aiModel](t, w.admin.Do(http.MethodPost, "/api/v1/ai/models",
		`{"provider_id":"`+p.ID+`","model":"fake-chat","purpose":"chat","input_price_per_mtok":1,"output_price_per_mtok":2}`), http.StatusCreated)

	const from = "5491100000058"
	now := time.Now().UTC().Truncate(time.Second)
	get := func(c *testkit.Client, id string) toneConv {
		return testkit.Decode[toneConv](t, c.Do(http.MethodGet, "/api/v1/conversations/"+id, ""), http.StatusOK)
	}
	calls := func() int {
		return w.e.Count(`SELECT count(*) FROM ai_usage WHERE tenant_id = $1 AND feature = 'tone'`, w.tenant)
	}

	// Off: the customer writes and nothing is read.
	w.inbound("wamid.T1", from, "Hola, una consulta", now)
	conv := w.conversation(from)
	time.Sleep(time.Second)
	require.Equal(t, 0, calls())
	require.Nil(t, get(w.admin, conv.ID).Tone)

	// On, with the classification model (no model of its own) and the priority switch.
	w.admin.Do(http.MethodPut, "/api/v1/ai/settings", `{"enabled":true,"models":{"classify":"`+m.ID+`"},"auto_tone":true,"tone_raises_priority":true,"daily_calls_per_user":200,"version":0}`)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM ai_settings WHERE tenant_id = $1 AND auto_tone AND tone_raises_priority`, w.tenant))
	// Spec 0075: a rule hears the new tone and tags the upset or urgent ones.
	rule := testkit.Decode[struct {
		ID string `json:"id"`
	}](t, w.admin.Do(http.MethodPost, "/api/v1/automations", `{"name":"Cliente molesto","event":"tone_changed",
		"conditions":{"match":"all","conditions":[{"field":"tone","op":"in","values":["negative","urgent"]}]},
		"actions":[{"type":"add_tags","tags":["molesto"]}]}`), http.StatusCreated).ID
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPatch, "/api/v1/automations/"+rule+"/active", `{"active":true}`).Code)
	require.Equal(t, http.StatusUnprocessableEntity, w.admin.Do(http.MethodPost, "/api/v1/automations", `{"name":"Mal","event":"tone_changed",
		"conditions":{"match":"all","conditions":[{"field":"tone","op":"in","values":["angry"]}]},"actions":[{"type":"add_tags","tags":["x"]}]}`).Code)
	tagged := func() int {
		return w.e.Count(`SELECT count(*) FROM automation_runs WHERE tenant_id = $1 AND conversation_id = $2 AND outcome = 'acted'`, w.tenant, conv.ID)
	}

	// Three upset messages in a row: one call, the conversation marked, priority high once.
	w.inbound("wamid.T2", from, "Estoy muy molesto", now.Add(time.Second))
	w.inbound("wamid.T3", from, "Nadie me responde", now.Add(2*time.Second))
	w.inbound("wamid.T4", from, "Es terrible", now.Add(3*time.Second))
	waitFor(t, "tone read", func() bool { return get(w.admin, conv.ID).Tone != nil })
	c := get(w.admin, conv.ID)
	assert.Equal(t, "negative", c.Tone.Value)
	assert.False(t, c.Tone.Urgent)
	assert.Equal(t, "El cliente está molesto", c.Tone.Reason)
	assert.Equal(t, "high", c.Priority)
	assert.Equal(t, 1, calls(), "messages in a row cost one call")
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM ai_usage WHERE tenant_id = $1 AND feature = 'tone' AND user_id IS NULL AND result = 'ok'`, w.tenant),
		"the call is the company's")
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1 AND conversation_id = $2
		AND kind = 'tone_priority_raised' AND actor_type = 'system' AND fields = ARRAY['none','high']`, w.tenant, conv.ID))
	assert.NotContains(t, fake.LastUserText(), "Agent", "only the customer's lines are sent")
	waitFor(t, "the rule tagged it", func() bool { return tagged() == 1 })
	assert.Contains(t, get(w.admin, conv.ID).Tags, "molesto")

	// The list filters the upset ones.
	list := testkit.Decode[struct{ Items []toneConv }](t, w.admin.Do(http.MethodGet, "/api/v1/conversations?tone=upset", ""), http.StatusOK).Items
	require.Len(t, list, 1)
	assert.Equal(t, conv.ID, list[0].ID)

	// A person lowers it: still upset, it stays where they put it.
	w.admin.Extra = map[string]string{"If-Match": `"` + itoa(c.Version) + `"`}
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/conversations/"+conv.ID+"/priority", `{"priority":"medium"}`).Code)
	w.admin.Extra = nil
	w.inbound("wamid.T5", from, "Sigo molesto", now.Add(4*time.Second))
	waitFor(t, "second reading", func() bool { return calls() == 2 })
	w.settle()
	assert.Equal(t, "medium", get(w.admin, conv.ID).Priority, "the person wins")
	assert.Equal(t, 1, tagged(), "the same tone again is no new event for rules")

	// Worse: urgent raises it again.
	w.inbound("wamid.T6", from, "Es urgente, molesto", now.Add(5*time.Second))
	waitFor(t, "urgent", func() bool { return get(w.admin, conv.ID).Priority == "urgent" })
	assert.True(t, get(w.admin, conv.ID).Tone.Urgent)
	waitFor(t, "urgency is a change rules hear", func() bool { return tagged() == 2 })

	// Thanks: the tone changes, the priority does not go down.
	w.inbound("wamid.T7", from, "Muchas gracias", now.Add(6*time.Second))
	waitFor(t, "positive", func() bool { t := get(w.admin, conv.ID).Tone; return t != nil && t.Value == "positive" })
	assert.Equal(t, "urgent", get(w.admin, conv.ID).Priority)
	assert.Empty(t, testkit.Decode[struct{ Items []toneConv }](t, w.admin.Do(http.MethodGet, "/api/v1/conversations?tone=upset", ""), http.StatusOK).Items)

	// Another company sees nothing.
	assert.Equal(t, http.StatusNotFound, out.Do(http.MethodGet, "/api/v1/conversations/"+conv.ID, "").Code)

	// Spec 0076: the tone report counts the conversation by its last tone and the two raises.
	type toneGroup struct {
		Tone          string `json:"tone"`
		Conversations int64  `json:"conversations"`
		ReplySeconds  *int64 `json:"reply_seconds"`
	}
	type toneReport struct {
		Conversations  int64       `json:"conversations"`
		Groups         []toneGroup `json:"groups"`
		PriorityRaises int64       `json:"priority_raises"`
	}
	day := time.Now().UTC().Format("2006-01-02")
	rep := testkit.Decode[toneReport](t, w.admin.Do(http.MethodGet, "/api/v1/reports/tone?from="+day+"&to="+day, ""), http.StatusOK)
	assert.Equal(t, int64(1), rep.Conversations)
	require.Len(t, rep.Groups, 5)
	assert.Equal(t, []string{"urgent", "negative", "neutral", "positive", "unread"},
		[]string{rep.Groups[0].Tone, rep.Groups[1].Tone, rep.Groups[2].Tone, rep.Groups[3].Tone, rep.Groups[4].Tone})
	assert.Equal(t, int64(1), rep.Groups[3].Conversations, "the last reading was positive")
	assert.Nil(t, rep.Groups[3].ReplySeconds, "nobody answered yet")
	assert.Equal(t, int64(2), rep.PriorityRaises, "high, then urgent")
	outRep := testkit.Decode[toneReport](t, out.Do(http.MethodGet, "/api/v1/reports/tone?from="+day+"&to="+day, ""), http.StatusOK)
	assert.Equal(t, int64(0), outRep.Conversations)
	assert.Equal(t, int64(0), outRep.PriorityRaises)
}
