//go:build integration

package bootstrap_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

// autoResolve runs the job that closes idle conversations and waits for it to finish.
func (w *automationWorld) autoResolve() {
	w.e.T.Helper()
	w.e.Exec(`INSERT INTO river_job (kind, args, max_attempts) VALUES ('automations.auto_resolve', '{}', 1)`)
	w.wait("auto resolve ran", func() bool {
		return w.e.Count(`SELECT count(*) FROM river_job WHERE kind = 'automations.auto_resolve' AND state NOT IN ('completed', 'discarded', 'cancelled')`) == 0
	})
}

// idle moves the last activity of a conversation back, and says whether its contact waits.
func (w *automationWorld) idle(conv, ago string, waiting bool) {
	w.e.T.Helper()
	w.e.Exec(`UPDATE conversations SET last_activity_at = now() - $2::interval,
		awaiting_reply_since = CASE WHEN $3 THEN now() - $2::interval END WHERE id = $1`, conv, ago, waiting)
}

func (w *automationWorld) status(conv string) string {
	w.e.T.Helper()
	var s string
	require.NoError(w.e.T, w.e.DB.Pool.QueryRow(w.e.T.Context(), `SELECT status FROM conversations WHERE id = $1`, conv).Scan(&s))
	return s
}

// Spec 0082: an inbox resolves by itself the conversations idle for its hours, after its
// closing message; one whose contact waits stays open unless the inbox says otherwise.
func TestAutoResolve_ClosesIdleConversations(t *testing.T) {
	w := newAutomationWorld(t)

	// Out of range hours are refused; an agent cannot change them.
	assert.Equal(t, http.StatusUnprocessableEntity, w.admin.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox+"/auto-replies",
		`{"time_zone":"","hours":[],"greeting_message":"","out_of_office_message":"","auto_resolve_hours":3000,"auto_resolve_message":"","auto_resolve_waiting":false,"version":0}`).Code)
	saved := testkit.Decode[struct {
		Version          int    `json:"version"`
		AutoResolveHours int    `json:"auto_resolve_hours"`
		Message          string `json:"auto_resolve_message"`
	}](t, w.admin.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox+"/auto-replies",
		`{"time_zone":"","hours":[],"greeting_message":"","out_of_office_message":"","auto_resolve_hours":24,"auto_resolve_message":"Cerramos la conversación por falta de actividad","auto_resolve_waiting":false,"version":0}`),
		http.StatusOK)
	require.Equal(t, 24, saved.AutoResolveHours)
	require.Equal(t, "Cerramos la conversación por falta de actividad", saved.Message)

	idle := w.write("c1", "hola")
	waiting := w.write("c2", "¿hay alguien?")
	recent := w.write("c3", "buenas")
	w.idle(idle, "25 hours", false)
	w.idle(waiting, "25 hours", true)
	w.idle(recent, "2 hours", false)

	w.autoResolve()
	assert.Equal(t, "resolved", w.status(idle))
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND direction = 'outgoing'
		AND body = 'Cerramos la conversación por falta de actividad'`, idle), "the closing message goes first")
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'resolved'`, idle))
	assert.Equal(t, "open", w.status(waiting), "a contact waiting for a reply is never left unanswered")
	assert.Equal(t, "open", w.status(recent))

	// A second run does nothing more.
	w.autoResolve()
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND direction = 'outgoing'`, idle))

	// The inbox may close those that wait too.
	testkit.Decode[map[string]any](t, w.admin.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox+"/auto-replies",
		`{"time_zone":"","hours":[],"greeting_message":"","out_of_office_message":"","auto_resolve_hours":24,"auto_resolve_message":"","auto_resolve_waiting":true,"version":1}`),
		http.StatusOK)
	w.autoResolve()
	assert.Equal(t, "resolved", w.status(waiting))
	assert.Equal(t, 0, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND direction = 'outgoing'`, waiting),
		"without a closing message nothing is sent")

	// A reply scheduled to go keeps it open (spec 0083).
	sched := w.write("c5", "te aviso mañana")
	w.schedule(w.admin, sched, "¿Pudiste verlo?", "ar1", "")
	w.idle(sched, "30 hours", false)
	w.autoResolve()
	assert.Equal(t, "open", w.status(sched))

	// A conversation with a required attribute empty waits for a person.
	testkit.Decode[attrDef](t, w.admin.Do(http.MethodPost, "/api/v1/attributes",
		`{"model":"conversation","key":"reason","name":"Motivo","type":"list","options":["Precio","Otro"],"required_to_resolve":true}`), http.StatusCreated)
	needs := w.write("c4", "hola otra vez")
	w.idle(needs, "30 hours", false)
	w.autoResolve()
	assert.Equal(t, "open", w.status(needs))

	// Turned off, nothing closes.
	testkit.Decode[map[string]any](t, w.admin.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox+"/auto-replies",
		`{"time_zone":"","hours":[],"greeting_message":"","out_of_office_message":"","auto_resolve_hours":0,"auto_resolve_message":"x","auto_resolve_waiting":true,"version":2}`),
		http.StatusOK)
	w.idle(recent, "40 hours", false)
	w.autoResolve()
	assert.Equal(t, "open", w.status(recent))
}
