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

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/simulator"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// automationWorld is a company with one simulator inbox that does not assign by itself, an
// admin and an agent, and the worker running.
type automationWorld struct {
	e          *testkit.Env
	tenant     uuid.UUID
	inbox      string
	admin, ana *testkit.Client
	sender     *simulator.Sender
	sent       int
}

func newAutomationWorld(t *testing.T, opts ...testkit.Option) *automationWorld {
	t.Helper()
	e := testkit.New(t, opts...)
	e.WithWorker()
	tenant := e.Company("Acme", nil)
	w := &automationWorld{e: e, tenant: tenant}
	w.admin = e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	w.ana = e.Login(mustUser(e, "ana@example.com", tenant, "agent"))
	w.admin.Activate(tenant)
	w.ana.Activate(tenant)
	path := connectSimulator(t, w.admin, "auto")
	srv := httptest.NewServer(e.Handler)
	t.Cleanup(srv.Close)
	w.sender = &simulator.Sender{URL: srv.URL + path, Secret: []byte(signingSecret)}
	require.NoError(t, e.DB.Pool.QueryRow(context.Background(), `SELECT id::text FROM inboxes WHERE tenant_id = $1`, tenant).Scan(&w.inbox))
	e.Exec(`UPDATE inboxes SET auto_assign = false WHERE tenant_id = $1`, tenant)
	return w
}

// write sends a message of the contact and waits until it is stored; it returns the id of
// its conversation.
func (w *automationWorld) write(contact, text string) string {
	w.e.T.Helper()
	w.sent++
	n := strconv.Itoa(w.sent)
	_, err := w.sender.Send(context.Background(), []channels.InboundEvent{
		simulator.Message("ev-"+n, contact, "pm-"+n, text, time.Now().UTC()),
	}, simulator.Plan{})
	require.NoError(w.e.T, err)
	waitFor(w.e.T, "message stored", func() bool {
		return w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND direction = 'incoming'`, w.tenant) == w.sent
	})
	var id string
	require.NoError(w.e.T, w.e.DB.Pool.QueryRow(context.Background(), `SELECT cv.id::text FROM conversations cv
		JOIN contact_identities ci ON ci.contact_id = cv.contact_id AND ci.tenant_id = cv.tenant_id
		WHERE cv.tenant_id = $1 AND ci.external_id = $2 ORDER BY cv.created_at DESC LIMIT 1`, w.tenant, contact).Scan(&id))
	return id
}

// rule creates a rule from its JSON fields and turns it on; it returns its id.
func (w *automationWorld) rule(fields string) string {
	w.e.T.Helper()
	created := testkit.Decode[struct {
		ID     string `json:"id"`
		Active bool   `json:"active"`
	}](w.e.T, w.admin.Do(http.MethodPost, "/api/v1/automations", fields), http.StatusCreated)
	require.False(w.e.T, created.Active, "a new rule is saved inactive")
	testkit.Decode[map[string]any](w.e.T, w.admin.Do(http.MethodPatch, "/api/v1/automations/"+created.ID+"/active", `{"active":true}`), http.StatusOK)
	return created.ID
}

// wait is waitFor that shows the warnings of the worker and the automation jobs when the
// condition never holds.
func (w *automationWorld) wait(what string, cond func() bool) {
	w.e.T.Helper()
	if assert.Eventually(w.e.T, cond, 20*time.Second, 50*time.Millisecond, what) {
		return
	}
	for _, l := range strings.Split(w.e.Logs.String(), "\n") {
		if strings.Contains(l, `"level":"WARN"`) || strings.Contains(l, `"level":"ERROR"`) {
			w.e.T.Log(l)
		}
	}
	rows, err := w.e.DB.Pool.Query(context.Background(), `SELECT state, args::text, coalesce(array_to_string(errors::text[], ' | '), '') FROM river_job WHERE kind LIKE 'automations.%' ORDER BY id`)
	if err == nil {
		for rows.Next() {
			var state, args, errs string
			_ = rows.Scan(&state, &args, &errs)
			w.e.T.Logf("job %s %s %s", state, args, errs)
		}
		rows.Close()
	}
	w.e.T.FailNow()
}

func (w *automationWorld) outcomes(rule string) map[string]int {
	w.e.T.Helper()
	rows, err := w.e.DB.Pool.Query(context.Background(), `SELECT outcome, count(*) FROM automation_runs WHERE tenant_id = $1 AND rule_id = $2 GROUP BY outcome`, w.tenant, rule)
	require.NoError(w.e.T, err)
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var o string
		var n int
		require.NoError(w.e.T, rows.Scan(&o, &n))
		out[o] = n
	}
	return out
}

func TestAutomations_ManageRules(t *testing.T) {
	w := newAutomationWorld(t)
	rule := `{"name":"Facturas","event":"message_received","conditions":{"match":"all","conditions":[{"field":"message.text","op":"contains_any","values":["factura"]}]},"actions":[{"type":"add_tags","tags":["facturacion"]}]}`

	assert.Equal(t, http.StatusForbidden, w.ana.Do(http.MethodGet, "/api/v1/automations", "").Code, "only admins")
	assert.Equal(t, http.StatusForbidden, w.ana.Do(http.MethodPost, "/api/v1/automations", rule).Code)

	created := testkit.Decode[struct {
		ID       string `json:"id"`
		Version  int    `json:"version"`
		Position int    `json:"position"`
	}](t, w.admin.Do(http.MethodPost, "/api/v1/automations", rule), http.StatusCreated)
	assert.Equal(t, 1, created.Position)
	assert.Equal(t, "automation_name_taken", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/automations", rule), http.StatusConflict))

	// A message condition on an event without a message, and an unknown variable.
	bad := `{"name":"Mal","event":"conversation_created","conditions":{"match":"all","conditions":[{"field":"message.text","op":"contains_any","values":["x"]}]},"actions":[{"type":"add_tags","tags":["x"]}]}`
	rec := w.admin.Do(http.MethodPost, "/api/v1/automations", bad)
	assert.Equal(t, "validation_failed", testkit.Code(t, rec, http.StatusUnprocessableEntity))
	assert.Contains(t, rec.Body.String(), "conditions.conditions[0]")
	bad = `{"name":"Mal","event":"conversation_created","conditions":{"match":"all","conditions":[]},"actions":[{"type":"send_message","body":"Hola {{contact.edad}}"}]}`
	assert.Contains(t, w.admin.Do(http.MethodPost, "/api/v1/automations", bad).Body.String(), "unknown_variable")
	bad = `{"name":"Mal","event":"conversation_created","conditions":{"match":"all","conditions":[{"field":"inbox","op":"in","values":["` + uuid.NewString() + `"]}]},"actions":[{"type":"resolve"}]}`
	assert.Contains(t, w.admin.Do(http.MethodPost, "/api/v1/automations", bad).Body.String(), "unknown_reference")

	// Change at the version read; a stale version is a conflict.
	upd := strings.Replace(rule, `{"name":"Facturas"`, `{"version":1,"name":"Facturas y pagos"`, 1)
	testkit.Decode[map[string]any](t, w.admin.Do(http.MethodPut, "/api/v1/automations/"+created.ID, upd), http.StatusOK)
	assert.Equal(t, "version_conflict", testkit.Code(t, w.admin.Do(http.MethodPut, "/api/v1/automations/"+created.ID, upd), http.StatusConflict))

	clone := testkit.Decode[struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Active bool   `json:"active"`
	}](t, w.admin.Do(http.MethodPost, "/api/v1/automations/"+created.ID+"/clone", `{"prefix":"Copia de"}`), http.StatusCreated)
	assert.Equal(t, "Copia de Facturas y pagos", clone.Name)
	assert.False(t, clone.Active)

	assert.Equal(t, "invalid_order", testkit.Code(t, w.admin.Do(http.MethodPut, "/api/v1/automations/order", `{"ids":["`+clone.ID+`"]}`), http.StatusUnprocessableEntity))
	assert.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodPut, "/api/v1/automations/order", `{"ids":["`+clone.ID+`","`+created.ID+`"]}`).Code)
	list := testkit.Decode[struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/automations", ""), http.StatusOK)
	require.Len(t, list.Items, 2)
	assert.Equal(t, clone.ID, list.Items[0].ID)

	assert.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, "/api/v1/automations/"+clone.ID, "").Code)
	assert.Equal(t, http.StatusNotFound, w.admin.Do(http.MethodGet, "/api/v1/automations/"+clone.ID, "").Code)
}

func TestAutomations_RuleActsOnceOnIncomingMessage(t *testing.T) {
	w := newAutomationWorld(t)
	id := w.rule(`{"name":"Facturas","event":"message_received","conditions":{"match":"all","conditions":[{"field":"message.text","op":"contains_any","values":["factura"]}]},"actions":[{"type":"add_tags","tags":["facturacion"]},{"type":"set_priority","priority":"high"},{"type":"add_note","body":"Cliente {{contact.name}} pide su factura"}]}`)

	conv := w.write("c1", "Necesito mi FÁCTURA de marzo") // case and accents do not matter
	w.wait("rule acted", func() bool { return w.outcomes(id)["acted"] == 1 })
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_tags WHERE conversation_id = $1 AND tag = 'facturacion'`, conv))
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND priority = 'high'`, conv))
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND kind = 'note' AND sender_type = 'automation' AND sender_label = 'Facturas'`, conv))
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'automation_applied' AND actor_type = 'automation' AND actor_label = 'Facturas'`, conv))

	w.write("c1", "gracias")
	w.wait("second message evaluated", func() bool { return w.outcomes(id)["no_match"] == 1 })
	assert.Equal(t, 1, w.outcomes(id)["acted"])

	// The history through the API.
	runs := testkit.Decode[struct {
		Items []struct {
			Outcome string `json:"outcome"`
			Actions []struct {
				Result string `json:"result"`
			} `json:"actions"`
		} `json:"items"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/automations/"+id+"/runs?limit=1", ""), http.StatusOK)
	require.Len(t, runs.Items, 1)
	assert.Equal(t, "no_match", runs.Items[0].Outcome)
}

func TestAutomations_StopAfterMatchAndRateLimit(t *testing.T) {
	w := newAutomationWorld(t)
	first := w.rule(`{"name":"Primera","event":"message_received","conditions":{"match":"all","conditions":[]},"actions":[{"type":"add_tags","tags":["uno"]}],"stop_after_match":true}`)
	second := w.rule(`{"name":"Segunda","event":"message_received","conditions":{"match":"all","conditions":[]},"actions":[{"type":"add_tags","tags":["dos"]}]}`)

	for i := range 7 {
		w.write("c1", "hola "+strconv.Itoa(i))
	}
	w.wait("all evaluated", func() bool {
		o := w.outcomes(first)
		return o["acted"]+o["skipped_rate"] == 7
	})
	o := w.outcomes(first)
	assert.Equal(t, 5, o["acted"], "five times per conversation and hour")
	assert.Equal(t, 2, o["skipped_rate"])
	// The second rule runs only when the first did not act.
	w.wait("second rule evaluated after the limit", func() bool { return w.outcomes(second)["acted"] == 2 })
}

func TestAutomations_LoopIsCut(t *testing.T) {
	w := newAutomationWorld(t)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPost, "/api/v1/inboxes/"+w.inbox+"/members", `{"user_ids":["`+w.ana.UserID.String()+`"]}`).Code)
	assign := w.rule(`{"name":"Asignar a Ana","event":"message_received","conditions":{"match":"all","conditions":[]},"actions":[{"type":"assign","user_id":"` + w.ana.UserID.String() + `"}]}`)
	ping := w.rule(`{"name":"Rebote","event":"conversation_assigned","conditions":{"match":"all","conditions":[]},"actions":[{"type":"add_tags","tags":["asignada"]},{"type":"unassign"}]}`)

	conv := w.write("c1", "hola")
	w.wait("chain evaluated", func() bool {
		o := w.outcomes(ping)
		return o["acted"] == 1 && o["skipped_loop"] == 1
	})
	assert.Equal(t, 1, w.outcomes(assign)["acted"])
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM automation_runs WHERE rule_id = $1 AND outcome = 'acted' AND depth = 1`, ping))
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND assignee_id IS NULL`, conv))
}

func TestAutomations_AutoRepliesGoOnce(t *testing.T) {
	w := newAutomationWorld(t)
	closed := strings.Repeat(`{"mode":"closed"},`, 6) + `{"mode":"closed"}`
	rec := w.admin.Do(http.MethodPut, "/api/v1/inboxes/"+w.inbox+"/auto-replies",
		`{"time_zone":"America/Argentina/Buenos_Aires","hours":[`+closed+`],"greeting_message":"Hola {{contact.name}}, gracias por escribir","out_of_office_message":"Estamos fuera de horario","version":0}`)
	saved := testkit.Decode[struct {
		Version int `json:"version"`
	}](t, rec, http.StatusOK)
	assert.Equal(t, 1, saved.Version)
	assert.Equal(t, http.StatusForbidden, w.ana.Do(http.MethodGet, "/api/v1/inboxes/"+w.inbox+"/auto-replies", "").Code)

	conv := w.write("c1", "hola")
	w.wait("greeting and out of office sent", func() bool {
		return w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND sender_type = 'automation'`, conv) == 2
	})
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND sender_label = 'greeting' AND kind = 'message'`, conv))
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND sender_label = 'out_of_office'`, conv))

	w.write("c1", "sigo acá")
	time.Sleep(time.Second) // a second evaluation must send nothing
	w.wait("evaluated", func() bool {
		return w.e.Count(`SELECT count(*) FROM river_job WHERE kind = 'automations.evaluate' AND state <> 'completed'`) == 0
	})
	assert.Equal(t, 2, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND sender_type = 'automation'`, conv), "once per conversation (and day)")
}

func TestAutomations_TestChangesNothingAndSnooze(t *testing.T) {
	w := newAutomationWorld(t)
	conv := w.write("c1", "quiero cancelar")
	w.write("c2", "hola")

	before := w.e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1`, w.tenant)
	res := testkit.Decode[struct {
		Sample  int `json:"sample"`
		Matched int `json:"matched"`
		Items   []struct {
			ConversationID string `json:"conversation_id"`
		} `json:"items"`
	}](t, w.admin.Do(http.MethodPost, "/api/v1/automations/test",
		`{"name":"Bajas","event":"message_received","conditions":{"match":"all","conditions":[{"field":"message.text","op":"contains_any","values":["cancelar"]}]},"actions":[{"type":"snooze","hours":2}]}`), http.StatusOK)
	assert.Equal(t, 2, res.Sample)
	assert.Equal(t, 1, res.Matched)
	require.Len(t, res.Items, 1)
	assert.Equal(t, conv, res.Items[0].ConversationID)
	assert.Equal(t, before, w.e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1`, w.tenant), "a test changes nothing")
	assert.Equal(t, 0, w.e.Count(`SELECT count(*) FROM automation_runs WHERE tenant_id = $1`, w.tenant))

	w.rule(`{"name":"Bajas","event":"message_received","conditions":{"match":"all","conditions":[{"field":"message.text","op":"contains_any","values":["cancelar"]}]},"actions":[{"type":"snooze","hours":2}]}`)
	conv3 := w.write("c3", "quiero CANCELAR el plan")
	w.wait("snoozed", func() bool {
		return w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND status = 'snoozed' AND snoozed_until > now() + interval '1 hour'`, conv3) == 1
	})
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'snoozed' AND actor_type = 'automation'`, conv3))
}
