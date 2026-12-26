//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

// fireWaits makes the waits of the kind due and runs the job that fires them.
func (w *automationWorld) fireWaits(kind string, ago time.Duration) {
	w.e.T.Helper()
	w.e.Exec(`UPDATE automation_waits SET due_at = now() - $2::interval WHERE tenant_id = $1 AND kind = $3 AND status = 'pending'`,
		w.tenant, ago.String(), kind)
	w.e.Exec(`INSERT INTO river_job (kind, args, max_attempts) VALUES ('automations.waits', '{}', 1)`)
	w.wait("due waits fired", func() bool {
		return w.e.Count(`SELECT count(*) FROM automation_waits WHERE tenant_id = $1 AND kind = $2 AND status IN ('pending', 'executing')
			AND due_at <= now()`, w.tenant, kind) == 0
	})
}

func (w *automationWorld) waits(conv, kind, status string) int {
	return w.e.Count(`SELECT count(*) FROM automation_waits WHERE conversation_id = $1 AND kind = $2 AND status = $3`, conv, kind, status)
}

func (w *automationWorld) reply(conv, body, client string) {
	w.e.T.Helper()
	require.Equal(w.e.T, http.StatusCreated, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages",
		`{"kind":"message","body":"`+body+`","client_message_id":"`+client+`"}`).Code)
}

func TestAutomations_RulesThatWait(t *testing.T) {
	w := newAutomationWorld(t)

	// The wait is required with the two events and refused with the others.
	for _, body := range []string{
		`{"name":"x","event":"no_team_reply","conditions":{"match":"all","conditions":[]},"actions":[{"type":"add_tags","tags":["x"]}]}`,
		`{"name":"x","event":"no_team_reply","wait_minutes":5,"conditions":{"match":"all","conditions":[]},"actions":[{"type":"add_tags","tags":["x"]}]}`,
		`{"name":"x","event":"message_received","wait_minutes":30,"conditions":{"match":"all","conditions":[]},"actions":[{"type":"add_tags","tags":["x"]}]}`,
	} {
		assert.Equal(t, http.StatusUnprocessableEntity, w.admin.Do(http.MethodPost, "/api/v1/automations", body).Code, body)
	}

	team := w.rule(`{"name":"Sin respuesta","event":"no_team_reply","wait_minutes":30,"conditions":{"match":"all","conditions":[]},"actions":[{"type":"add_tags","tags":["sin-respuesta"]}]}`)
	customer := w.rule(`{"name":"Seguimiento","event":"no_customer_reply","wait_minutes":1440,"conditions":{"match":"all","conditions":[]},"actions":[{"type":"send_message","body":"¿Pudiste verlo?"}]}`)
	got := testkit.Decode[struct {
		WaitMinutes *int `json:"wait_minutes"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/automations/"+customer, ""), http.StatusOK)
	require.NotNil(t, got.WaitMinutes)
	assert.Equal(t, 1440, *got.WaitMinutes)

	// The contact writes twice: one wait, whose time does not move.
	conv := w.write("w1", "Hola")
	require.Equal(t, 1, w.waits(conv, "no_team_reply", "pending"))
	var due time.Time
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(), `SELECT due_at FROM automation_waits WHERE conversation_id = $1`, conv).Scan(&due))
	w.write("w1", "¿Hay alguien?")
	require.Equal(t, 1, w.waits(conv, "no_team_reply", "pending"))
	var due2 time.Time
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(), `SELECT due_at FROM automation_waits WHERE conversation_id = $1`, conv).Scan(&due2))
	assert.True(t, due.Equal(due2), "a new message of the contact does not move the wait")

	// Due with nobody answering: the rule acts once.
	w.fireWaits("no_team_reply", time.Minute)
	assert.Equal(t, 1, w.waits(conv, "no_team_reply", "executed"))
	assert.Equal(t, 1, w.outcomes(team)["acted"])
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_tags WHERE conversation_id = $1 AND tag = 'sin-respuesta'`, conv))

	// A person answers twice: one wait of the customer kind, moved to the last answer.
	w.reply(conv, "Hola, ¿en qué te ayudo?", "a-1")
	require.Equal(t, 1, w.waits(conv, "no_customer_reply", "pending"))
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(), `SELECT due_at FROM automation_waits WHERE conversation_id = $1 AND kind = 'no_customer_reply'`, conv).Scan(&due))
	time.Sleep(20 * time.Millisecond)
	w.reply(conv, "Te paso el presupuesto", "a-2")
	require.Equal(t, 1, w.waits(conv, "no_customer_reply", "pending"))
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(), `SELECT due_at FROM automation_waits WHERE conversation_id = $1 AND kind = 'no_customer_reply'`, conv).Scan(&due2))
	assert.True(t, due2.After(due), "a new answer of a person moves the wait")

	// The contact answers before it is due: the episode moved and the rule does not act.
	w.write("w1", "Gracias, lo miro")
	w.fireWaits("no_customer_reply", time.Minute)
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM automation_waits WHERE conversation_id = $1 AND kind = 'no_customer_reply' AND skip_reason = 'episode_moved'`, conv))
	assert.Empty(t, w.outcomes(customer))

	// The no_team_reply wait of that message ends when a person answers.
	w.reply(conv, "Perfecto, quedo atento", "a-3")
	w.fireWaits("no_team_reply", time.Minute)
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM automation_waits WHERE conversation_id = $1 AND kind = 'no_team_reply' AND skip_reason = 'episode_moved'`, conv))
	assert.Equal(t, 1, w.outcomes(team)["acted"])

	// Now the contact stays quiet: the follow-up goes out as the rule, once.
	w.fireWaits("no_customer_reply", time.Minute)
	assert.Equal(t, 1, w.outcomes(customer)["acted"])
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND sender_type = 'automation' AND body = '¿Pudiste verlo?'`, conv))
	// The rule's own message arms nothing.
	assert.Equal(t, 0, w.waits(conv, "no_customer_reply", "pending"))

	// A wait due long ago (after an outage) does not act.
	conv2 := w.write("w2", "Hola")
	w.fireWaits("no_team_reply", 4*24*time.Hour)
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM automation_waits WHERE conversation_id = $1 AND skip_reason = 'expired'`, conv2))
	assert.Equal(t, 1, w.outcomes(team)["acted"])

	// A rule turned off drops its armed waits.
	conv3 := w.write("w3", "Hola")
	require.Equal(t, 1, w.waits(conv3, "no_team_reply", "pending"))
	testkit.Decode[map[string]any](t, w.admin.Do(http.MethodPatch, "/api/v1/automations/"+team+"/active", `{"active":false}`), http.StatusOK)
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM automation_waits WHERE conversation_id = $1 AND skip_reason = 'rule_changed'`, conv3))

}
