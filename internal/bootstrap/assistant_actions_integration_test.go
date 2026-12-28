//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

func (w *assistantWorld) actions(body string) {
	w.e.T.Helper()
	a := testkit.Decode[map[string]any](w.e.T, w.admin.Do(http.MethodGet, "/api/v1/ai/assistant", ""), http.StatusOK)
	rec := w.admin.Do(http.MethodPut, "/api/v1/ai/assistant",
		`{"enabled":true,"name":"Lucía","guidelines":"","guardrails":"","handoff_message":"Te paso con una persona del equipo.","model_id":null,"max_replies":5,`+
			`"actions":`+body+`,"version":`+strconv.Itoa(int(a["version"].(float64)))+`}`)
	require.Equal(w.e.T, http.StatusOK, rec.Code, rec.Body.String())
}

func (w *assistantWorld) one(query string, args ...any) string {
	w.e.T.Helper()
	var s string
	require.NoError(w.e.T, w.e.DB.Pool.QueryRow(context.Background(), query, args...).Scan(&s))
	return s
}

// TestAssistantActions covers spec 0064 §4.2 with the fake provider: the assistant takes
// the actions the settings allow (a label of the list, the priority, an empty contact field),
// records the ones they do not, hands over to a team with a note, and resolves when the
// customer says the matter is settled.
func TestAssistantActions_OnlyWhatTheSettingsAllow(t *testing.T) {
	w := newAssistantWorld(t, "5")
	team := testkit.Decode[struct {
		ID string `json:"id"`
	}](t, w.admin.Do(http.MethodPost, "/api/v1/teams", `{"name":"Ventas","description":""}`), http.StatusCreated).ID

	// A team of another company, or none at all, is refused.
	a := testkit.Decode[map[string]any](t, w.admin.Do(http.MethodGet, "/api/v1/ai/assistant", ""), http.StatusOK)
	require.Equal(t, "validation_failed", testkit.Code(t, w.admin.Do(http.MethodPut, "/api/v1/ai/assistant",
		`{"enabled":true,"name":"Lucía","guidelines":"","guardrails":"","handoff_message":"Te paso.","model_id":null,"max_replies":5,`+
			`"actions":{"labels":{"enabled":true,"allowed":[]},"priority":{"enabled":false},"contact_fields":{"enabled":false},`+
			`"conversation_attributes":{"enabled":false,"allowed":[]},"teams":{"enabled":false,"allowed":[]},"resolve":{"enabled":false,"message":""},"handoff_note":{"enabled":true}},`+
			`"version":`+strconv.Itoa(int(a["version"].(float64)))+`}`), http.StatusUnprocessableEntity))

	w.actions(`{"labels":{"enabled":true,"allowed":["Facturación"]},"priority":{"enabled":true},"contact_fields":{"enabled":true},` +
		`"conversation_attributes":{"enabled":false,"allowed":[]},"teams":{"enabled":true,"allowed":[{"team_id":"` + team + `","when":"Si quiere comprar"}]},` +
		`"resolve":{"enabled":true,"message":"¡Gracias por escribir!"},"handoff_note":{"enabled":true}}`)
	got := testkit.Decode[map[string]any](t, w.admin.Do(http.MethodGet, "/api/v1/ai/assistant", ""), http.StatusOK)["actions"].(map[string]any)
	require.Equal(t, []any{"facturación"}, got["labels"].(map[string]any)["allowed"], "labels are kept in lower case")

	// A label of the list, the priority and an empty email: done. A label off the list: refused.
	conv := w.write("act-1", "Pongan la etiqueta facturación, es urgente, mi correo es carla@example.com")
	w.wait("answered", func() bool { return len(w.assistantMessages(conv)) == 1 })
	require.Equal(t, "Anotado, gracias.", w.assistantMessages(conv)[0])
	require.Equal(t, "urgent", w.one(`SELECT priority FROM conversations WHERE id = $1`, conv))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_tags WHERE conversation_id = $1 AND tag = 'facturación'`, conv))
	require.Equal(t, "carla@example.com", w.one(`SELECT c.email FROM contacts c JOIN conversations v ON v.contact_id = c.id WHERE v.id = $1`, conv))
	require.Zero(t, w.events(conv, "assistant_action"))
	w.write("act-1", "Y la etiqueta vip, mi correo es otro@example.com")
	w.wait("answered again", func() bool { return len(w.assistantMessages(conv)) == 2 })
	require.Equal(t, 2, w.events(conv, "assistant_action"), "the label off the list and the email over a stored one are refused")
	require.Equal(t, "carla@example.com", w.one(`SELECT c.email FROM contacts c JOIN conversations v ON v.contact_id = c.id WHERE v.id = $1`, conv))
	require.Equal(t, "assistant", w.one(`SELECT actor_type FROM conversation_events WHERE conversation_id = $1 AND kind = 'assistant_action' LIMIT 1`, conv))

	// Handing over to the team, with a note for it.
	sales := w.write("act-2", "Quiero hablar con ventas para comprar")
	w.wait("handed to the team", func() bool { return !w.attended(sales) && w.events(sales, "assistant_handoff") == 1 })
	require.Equal(t, team, w.one(`SELECT team_id::text FROM conversations WHERE id = $1`, sales))
	require.Equal(t, "team", w.one(`SELECT reason FROM conversation_events WHERE conversation_id = $1 AND kind = 'assistant_handoff'`, sales))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND kind = 'note' AND body LIKE 'Quiere comprar:%'`, sales))

	// Resolving with the company's goodbye.
	done := w.write("act-3", "Ya está resuelto, gracias")
	w.wait("resolved", func() bool { return w.one(`SELECT status FROM conversations WHERE id = $1`, done) == "resolved" })
	require.Equal(t, []string{"¡Gracias por escribir!"}, w.assistantMessages(done))

	// With the actions off, the same words change nothing.
	w.actions(`{"labels":{"enabled":false,"allowed":[]},"priority":{"enabled":false},"contact_fields":{"enabled":false},` +
		`"conversation_attributes":{"enabled":false,"allowed":[]},"teams":{"enabled":false,"allowed":[]},"resolve":{"enabled":false,"message":""},"handoff_note":{"enabled":false}}`)
	off := w.write("act-4", "Es urgente")
	w.wait("answered off", func() bool { return len(w.assistantMessages(off)) == 1 })
	require.NotEqual(t, "urgent", w.one(`SELECT priority FROM conversations WHERE id = $1`, off))
	require.Equal(t, 1, w.events(off, "assistant_action"))
	human := w.write("act-5", "Quiero una persona")
	w.wait("handed over", func() bool { return w.events(human, "assistant_handoff") == 1 })
	require.Zero(t, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND kind = 'note'`, human), "the note is off")
}
