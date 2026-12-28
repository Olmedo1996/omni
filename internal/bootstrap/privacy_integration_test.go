//go:build integration

package bootstrap_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/telegram/telegramtest"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type privacySettingsBody struct {
	Rules  []string `json:"rules"`
	Custom []struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Pattern string `json:"pattern"`
	} `json:"custom"`
	Version int `json:"version"`
}

type redactedMsg struct {
	ID         string   `json:"id"`
	Body       string   `json:"body"`
	Redactions []string `json:"redactions"`
}

func privacyBody(t *testing.T, rules []string, custom []map[string]string, version int) string {
	t.Helper()
	if custom == nil {
		custom = []map[string]string{}
	}
	b, err := json.Marshal(map[string]any{"rules": rules, "custom": custom, "version": version})
	require.NoError(t, err)
	return string(b)
}

// Spec 0066 through the whole stack with a fake Telegram: a card the contact writes is hidden
// before the receipt, the message, the preview and the search see it; the rules are changed and
// tried by an admin only; what an agent sends is hidden before Telegram gets it; and the
// contact's own edit is hidden too.
func TestSensitiveData_Telegram(t *testing.T) {
	w := newTelegram(t)
	ctx := context.Background()
	ana := telegramtest.From{ID: 4200000301, FirstName: "Ana"}

	// Without settings only cards are hidden: the secret stays.
	require.Equal(t, http.StatusOK, w.deliver(w.tg.Message(ana, "mi tarjeta 4509 9535 6623 3704 y clave: abc123", nil), ""))
	w.settle()
	conv := w.conversation("4200000301")
	list := func() []redactedMsg {
		return testkit.Decode[struct {
			Items []redactedMsg `json:"items"`
		}](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv+"/messages", ""), http.StatusOK).Items
	}
	first := list()[0]
	require.Equal(t, "mi tarjeta **** **** **** 3704 y clave: abc123", first.Body)
	require.Equal(t, []string{"card"}, first.Redactions)
	require.Zero(t, w.e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND event::text LIKE '%4509 9535%'`, w.tenant))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND event->'redacted' ? 'card'`, w.tenant))
	require.Zero(t, w.e.Count(`SELECT count(*) FROM conversations WHERE tenant_id = $1 AND last_message_preview LIKE '%4509%'`, w.tenant))
	require.Zero(t, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND omni_search_vector(body) @@ to_tsquery('simple', '4509')`, w.tenant))

	// The settings: defaults, an agent may not read them, a wrong rule and a stale version are refused.
	st := testkit.Decode[privacySettingsBody](t, w.admin.Do(http.MethodGet, "/api/v1/privacy/settings", ""), http.StatusOK)
	require.Equal(t, []string{"card"}, st.Rules)
	require.Zero(t, st.Version)
	agent := w.e.Login(mustUser(w.e, "agent@example.com", w.tenant, "agent"))
	agent.Activate(w.tenant)
	require.Equal(t, http.StatusForbidden, agent.Do(http.MethodGet, "/api/v1/privacy/settings", "").Code)
	bad := privacyBody(t, []string{"card"}, []map[string]string{{"name": "Vacía", "pattern": "a*"}}, 0)
	require.Equal(t, http.StatusUnprocessableEntity, w.admin.Do(http.MethodPut, "/api/v1/privacy/settings", bad).Code)
	good := privacyBody(t, []string{"card", "secret", "ar_tax_id"}, []map[string]string{{"name": "Pedido", "pattern": `PED-\d{6}`}}, 0)
	st = testkit.Decode[privacySettingsBody](t, w.admin.Do(http.MethodPut, "/api/v1/privacy/settings", good), http.StatusOK)
	require.Equal(t, 1, st.Version)
	require.Len(t, st.Custom, 1)
	require.NotEmpty(t, st.Custom[0].ID)
	require.Equal(t, "version_conflict", testkit.Code(t, w.admin.Do(http.MethodPut, "/api/v1/privacy/settings", good), http.StatusConflict))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM audit_events WHERE tenant_id = $1 AND action = 'privacy.settings_changed'`, w.tenant))

	// Trying rules stores nothing.
	tried := testkit.Decode[struct {
		Text  string   `json:"text"`
		Found []string `json:"found"`
	}](t, w.admin.Do(http.MethodPost, "/api/v1/privacy/test", `{"text":"CUIT 20-12345678-6","rules":["ar_tax_id"],"custom":[]}`), http.StatusOK)
	require.Equal(t, "CUIT **-********-*", tried.Text)
	require.Equal(t, []string{"ar_tax_id"}, tried.Found)

	// What an agent sends is hidden before Telegram gets it.
	sent := w.send(conv, "p-1", "Tu pedido PED-123456 y tu CUIT 20-12345678-6")
	w.waitDelivery(sent.ID, "sent")
	require.Equal(t, "Tu pedido ********** y tu CUIT **-********-*", sent.Body)
	out := w.tg.Sent()
	require.Equal(t, "Tu pedido ********** y tu CUIT **-********-*", out[len(out)-1].Text)

	// The contact's edit of a message is hidden too, and its mark adds up.
	var msgID int64
	require.NoError(t, w.e.DB.Pool.QueryRow(ctx, `SELECT split_part(provider_message_id, ':', 2)::bigint FROM messages WHERE id = $1`, first.ID).Scan(&msgID))
	now := time.Now().UTC()
	require.Equal(t, http.StatusOK, w.deliver(w.tg.EditedUpdate(ana, msgID, "perdón, mi clave: otra99", now.Add(-time.Minute), now), ""))
	w.settle()
	var edited redactedMsg
	for _, m := range list() {
		if m.ID == first.ID {
			edited = m
		}
	}
	require.Equal(t, "perdón, mi clave: ********", edited.Body)
	require.ElementsMatch(t, []string{"card", "secret"}, edited.Redactions)
	require.Zero(t, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND body LIKE '%otra99%'`, w.tenant))

	// By hand: an agent may not; an admin hides part of the text, and the earlier texts, the
	// receipts' text and the audit say so.
	ownVersions := w.e.Count(`SELECT count(*) FROM message_versions WHERE message_id = $1`, first.ID)
	require.Positive(t, ownVersions, "the contact's edit kept the earlier text")
	redact := "/api/v1/conversations/" + conv + "/messages/" + first.ID + "/redact"
	require.Equal(t, http.StatusForbidden, agent.Do(http.MethodPost, redact, `{"all_text":true}`).Code)
	require.Equal(t, "invalid_range", testkit.Code(t, w.admin.Do(http.MethodPost, redact, `{}`), http.StatusUnprocessableEntity))
	require.Equal(t, "invalid_range", testkit.Code(t, w.admin.Do(http.MethodPost, redact, `{"ranges":[{"start":0,"end":999}]}`), http.StatusUnprocessableEntity))
	require.Equal(t, "file_not_in_message", testkit.Code(t, w.admin.Do(http.MethodPost, redact,
		`{"attachment_ids":["0190c7a0-0000-7000-8000-000000000001"]}`), http.StatusUnprocessableEntity))
	hidden := testkit.Decode[redactedMsg](t, w.admin.Do(http.MethodPost, redact, `{"ranges":[{"start":0,"end":6}]}`), http.StatusOK)
	require.Equal(t, "******, mi clave: ********", hidden.Body)
	require.ElementsMatch(t, []string{"card", "secret", "manual"}, hidden.Redactions)
	require.Zero(t, w.e.Count(`SELECT count(*) FROM message_versions WHERE message_id = $1`, first.ID))
	require.Zero(t, w.e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND event::text LIKE '%perdón%'`, w.tenant))
	require.Positive(t, w.e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND event->>'text' = $2`, w.tenant, hidden.Body))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM audit_events WHERE tenant_id = $1 AND action = 'messages.redacted'`, w.tenant))
	// Hiding the same again changes nothing and writes no second audit entry.
	again := testkit.Decode[redactedMsg](t, w.admin.Do(http.MethodPost, redact, `{"ranges":[{"start":0,"end":6}]}`), http.StatusOK)
	require.Equal(t, hidden.Body, again.Body)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM audit_events WHERE tenant_id = $1 AND action = 'messages.redacted'`, w.tenant))
	all := testkit.Decode[redactedMsg](t, w.admin.Do(http.MethodPost, redact, `{"all_text":true}`), http.StatusOK)
	require.Equal(t, "********", all.Body)
}

type historyReviewBody struct {
	ID           string `json:"id"`
	Status       string `json:"status"`
	Stage        string `json:"stage"`
	Scanned      int    `json:"scanned"`
	Changed      int    `json:"changed"`
	ChangedOther int    `json:"changed_other"`
}

// Spec 0066 §4.6: what was stored before a rule was on is hidden by a review of the history:
// the message, its earlier text, the preview and the receipts; one review at a time, and a stuck
// one gives way after a while.
func TestSensitiveData_HistoryReview(t *testing.T) {
	w := newTelegram(t)
	ana := telegramtest.From{ID: 4200000302, FirstName: "Ana"}

	// Only cards are on: the order number and the secret are stored as they came.
	require.Equal(t, http.StatusOK, w.deliver(w.tg.Message(ana, "pedido PED-654321 y clave: abc123", nil), ""))
	w.settle()
	conv := w.conversation("4200000302")
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND body LIKE '%abc123%'`, w.tenant))
	require.Positive(t, w.e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND event::text LIKE '%abc123%'`, w.tenant))

	// Without any review the state is empty; an agent may not start one.
	state := testkit.Decode[struct {
		Review *historyReviewBody `json:"review"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/privacy/history-review", ""), http.StatusOK)
	require.Nil(t, state.Review)
	agent := w.e.Login(mustUser(w.e, "agent-review@example.com", w.tenant, "agent"))
	agent.Activate(w.tenant)
	require.Equal(t, http.StatusForbidden, agent.Do(http.MethodPost, "/api/v1/privacy/history-review", "").Code)

	good := privacyBody(t, []string{"card", "secret"}, []map[string]string{{"name": "Pedido", "pattern": `PED-\d{6}`}}, 0)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/privacy/settings", good).Code)

	// One at a time: a running review refuses a second; once stuck it gives way and is failed.
	stuck := "0190c7a0-0000-7000-8000-0000000000aa"
	w.e.Exec(`INSERT INTO privacy_reviews (id, tenant_id, status, stage, created_at, updated_at) VALUES ($1, $2, 'running', 'messages', now(), now())`, stuck, w.tenant)
	require.Equal(t, "review_running", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/privacy/history-review", ""), http.StatusConflict))
	w.e.Exec(`UPDATE privacy_reviews SET updated_at = now() - interval '1 hour' WHERE id = $1`, stuck)
	started := testkit.Decode[historyReviewBody](t, w.admin.Do(http.MethodPost, "/api/v1/privacy/history-review", ""), http.StatusAccepted)
	require.Equal(t, "running", started.Status)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM privacy_reviews WHERE id = $1 AND status = 'failed'`, stuck))

	var last historyReviewBody
	waitFor(t, "history review done", func() bool {
		s := testkit.Decode[struct {
			Review *historyReviewBody `json:"review"`
		}](t, w.admin.Do(http.MethodGet, "/api/v1/privacy/history-review", ""), http.StatusOK)
		if s.Review == nil {
			return false
		}
		last = *s.Review
		return last.Status == "done"
	})
	require.Equal(t, started.ID, last.ID)
	require.Equal(t, "done", last.Stage)
	require.Equal(t, 1, last.Changed)
	require.Positive(t, last.ChangedOther, "the receipt changed too")
	require.Positive(t, last.Scanned)

	// Hidden everywhere it was stored, with its mark.
	msgs := testkit.Decode[struct {
		Items []redactedMsg `json:"items"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv+"/messages", ""), http.StatusOK).Items
	require.Equal(t, "pedido ********** y clave: ********", msgs[0].Body)
	require.ElementsMatch(t, []string{"secret", "custom:Pedido"}, msgs[0].Redactions)
	require.Zero(t, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND body LIKE '%abc123%'`, w.tenant))
	require.Zero(t, w.e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND event::text LIKE '%abc123%'`, w.tenant))
	require.Zero(t, w.e.Count(`SELECT count(*) FROM conversations WHERE tenant_id = $1 AND last_message_preview LIKE '%abc123%'`, w.tenant))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM audit_events WHERE tenant_id = $1 AND action = 'privacy.history_review_started'`, w.tenant))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM audit_events WHERE tenant_id = $1 AND action = 'privacy.history_review_finished'`, w.tenant))

	// A second review finds nothing more to hide.
	second := testkit.Decode[historyReviewBody](t, w.admin.Do(http.MethodPost, "/api/v1/privacy/history-review", ""), http.StatusAccepted)
	waitFor(t, "second review done", func() bool {
		return w.e.Count(`SELECT count(*) FROM privacy_reviews WHERE id = $1 AND status = 'done' AND changed = 0 AND changed_other = 0`, second.ID) == 1
	})
}
