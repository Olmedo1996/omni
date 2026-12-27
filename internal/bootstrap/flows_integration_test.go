//go:build integration

package bootstrap_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

// menuFlow asks Ventas or Soporte; Ventas asks the email, keeps it on the contact and hands
// over to people; Soporte thanks and resolves.
const menuFlow = `{"nodes":[
 {"id":"start","type":"start","position":{"x":0,"y":0},"data":{}},
 {"id":"menu","type":"question","position":{"x":0,"y":100},"data":{"text":"¿Ventas o soporte?","key":"area","options":[{"id":"ventas","title":"Ventas"},{"id":"soporte","title":"Soporte"}]}},
 {"id":"email","type":"ask","position":{"x":0,"y":200},"data":{"text":"¿Tu email?","key":"email","validate":"email","save_to":"contact.email","retry":"Ese email no parece válido."}},
 {"id":"sales","type":"handoff","position":{"x":0,"y":300},"data":{"text":"Te paso con ventas."}},
 {"id":"thanks","type":"message","position":{"x":200,"y":200},"data":{"text":"Gracias por escribir."}},
 {"id":"bye","type":"end","position":{"x":200,"y":300},"data":{"resolve":true}}
],"edges":[
 {"id":"e1","source":"start","source_handle":"next","target":"menu"},
 {"id":"e2","source":"menu","source_handle":"ventas","target":"email"},
 {"id":"e3","source":"menu","source_handle":"soporte","target":"thanks"},
 {"id":"e4","source":"email","source_handle":"next","target":"sales"},
 {"id":"e5","source":"thanks","source_handle":"next","target":"bye"}
]}`

type flowView struct {
	ID               string `json:"id"`
	Version          int    `json:"version"`
	Status           string `json:"status"`
	PublishedVersion int    `json:"published_version"`
	Problems         []struct {
		NodeID string `json:"node_id"`
		Handle string `json:"handle"`
		Code   string `json:"code"`
	} `json:"problems"`
}

// newFlowWorld is the automation world with the menu flow published and a rule that starts
// it in every new conversation.
func newFlowWorld(t *testing.T) (*automationWorld, string) {
	t.Helper()
	w := newAutomationWorld(t)
	f := testkit.Decode[flowView](t, w.admin.Do(http.MethodPost, "/api/v1/flows", `{"name":"Bienvenida","graph":`+menuFlow+`}`), http.StatusCreated)
	require.Equal(t, "draft", f.Status)
	require.Empty(t, f.Problems)
	pub := testkit.Decode[struct {
		Flow   flowView `json:"flow"`
		Number int      `json:"number"`
	}](t, w.admin.Do(http.MethodPost, "/api/v1/flows/"+f.ID+"/publish", `{"version":`+itoa(f.Version)+`}`), http.StatusOK)
	require.Equal(t, 1, pub.Number)
	require.Equal(t, "published", pub.Flow.Status)
	w.rule(`{"name":"Iniciar bienvenida","event":"conversation_created","conditions":{"match":"all","conditions":[]},"actions":[{"type":"start_flow","flow_id":"` + f.ID + `"}]}`)
	t.Cleanup(func() {
		if t.Failed() {
			t.Log(w.e.Logs.String())
		}
	})
	return w, f.ID
}

func jsonOf(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

func flowMessages(w *automationWorld, conv string) []string {
	w.e.T.Helper()
	rows, err := w.e.DB.Pool.Query(context.Background(),
		`SELECT body FROM messages WHERE conversation_id = $1 AND sender_type = 'automation' AND sender_label = 'Bienvenida' AND kind = 'message' ORDER BY seq`, conv)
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

func attendedByFlow(w *automationWorld, conv string) bool {
	return w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND flow_run_id IS NOT NULL AND status = 'pending' AND assignee_id IS NULL`, conv) == 1
}

func runState(w *automationWorld, conv string) string {
	w.e.T.Helper()
	var s string
	require.NoError(w.e.T, w.e.DB.Pool.QueryRow(context.Background(),
		`SELECT state || ':' || coalesce(reason, '') FROM flow_runs WHERE conversation_id = $1 ORDER BY started_at DESC LIMIT 1`, conv).Scan(&s))
	return s
}

// TestFlows_MenuAskAndHandoff covers spec 0063 §4 end to end: a rule starts the published
// flow, the customer picks an option by writing it, gives an invalid and then a valid email
// (kept on the contact), and the flow hands over with a note of the answers; the other option
// ends and resolves.
func TestFlows_MenuAskAndHandoff(t *testing.T) {
	w, _ := newFlowWorld(t)

	conv := w.write("cliente-1", "Hola")
	w.wait("the flow asks", func() bool { return len(flowMessages(w, conv)) == 1 })
	require.Equal(t, "¿Ventas o soporte?", flowMessages(w, conv)[0])
	require.True(t, attendedByFlow(w, conv))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'flow_started'`, conv))
	view := testkit.Decode[struct {
		Flow *struct {
			Name string `json:"name"`
		} `json:"flow"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv, ""), http.StatusOK)
	require.NotNil(t, view.Flow)
	require.Equal(t, "Bienvenida", view.Flow.Name)

	w.write("cliente-1", "Ventas")
	w.wait("the flow asks the email", func() bool { return len(flowMessages(w, conv)) == 2 })
	require.Equal(t, "¿Tu email?", flowMessages(w, conv)[1])
	w.write("cliente-1", "no tengo")
	w.wait("the flow repeats", func() bool { return len(flowMessages(w, conv)) == 3 })
	require.Equal(t, "Ese email no parece válido.", flowMessages(w, conv)[2])
	w.write("cliente-1", "Ana@Example.com")
	w.wait("handed over", func() bool { return !attendedByFlow(w, conv) && len(flowMessages(w, conv)) == 4 })
	require.Equal(t, "Te paso con ventas.", flowMessages(w, conv)[3])
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND status = 'open' AND flow_run_id IS NULL`, conv))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'flow_ended' AND reason = 'handoff'`, conv))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND kind = 'note' AND body LIKE '%email: ana@example.com%' AND body LIKE '%area: Ventas%'`, conv))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM contacts c JOIN conversations cv ON cv.contact_id = c.id WHERE cv.id = $1 AND c.email = 'ana@example.com'`, conv))
	require.Equal(t, "handed_off:handoff", runState(w, conv))

	// The flow said nothing more once handed over.
	w.write("cliente-1", "¿Hola?")
	time.Sleep(2 * time.Second)
	require.Len(t, flowMessages(w, conv), 4)

	other := w.write("cliente-2", "Buenas")
	w.wait("the flow asks", func() bool { return len(flowMessages(w, other)) == 1 })
	w.write("cliente-2", "2")
	w.wait("resolved", func() bool {
		return w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND status = 'resolved'`, other) == 1
	})
	require.Equal(t, []string{"¿Ventas o soporte?", "Gracias por escribir."}, flowMessages(w, other))
	require.Equal(t, "completed:completed", runState(w, other))
}

// TestFlows_PeopleTakeOver covers the stops of §4: a person answering takes the conversation
// from the flow, "Detener" leaves it in the queue, and resolving ends the run.
func TestFlows_PeopleTakeOver(t *testing.T) {
	w, _ := newFlowWorld(t)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPost, "/api/v1/inboxes/"+w.inbox+"/members", `{"user_ids":["`+w.admin.UserID.String()+`","`+w.ana.UserID.String()+`"]}`).Code)

	conv := w.write("cliente-1", "Hola")
	w.wait("the flow asks", func() bool { return len(flowMessages(w, conv)) == 1 })
	require.Equal(t, http.StatusCreated, w.ana.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages",
		`{"kind":"message","body":"Hola, soy Ana.","client_message_id":"ana-1"}`).Code)
	require.False(t, attendedByFlow(w, conv))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND assignee_id = $2 AND status = 'open'`, conv, w.ana.UserID))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'flow_ended' AND reason = 'agent_replied'`, conv))
	require.Equal(t, "stopped:agent_replied", runState(w, conv))
	w.write("cliente-1", "Ventas")
	time.Sleep(2 * time.Second)
	require.Len(t, flowMessages(w, conv), 1, "the flow does not answer over the agent")

	stop := w.write("cliente-2", "Hola")
	w.wait("the flow asks", func() bool { return len(flowMessages(w, stop)) == 1 })
	require.Equal(t, http.StatusOK, w.ana.Do(http.MethodPost, "/api/v1/conversations/"+stop+"/flow/stop", "").Code)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND status = 'open' AND assignee_id IS NULL AND flow_run_id IS NULL`, stop))
	assert.Equal(t, "flow_not_attended", testkit.Code(t, w.ana.Do(http.MethodPost, "/api/v1/conversations/"+stop+"/flow/stop", ""), http.StatusConflict))
	require.Equal(t, "stopped:stopped", runState(w, stop))

	res := w.write("cliente-3", "Hola")
	w.wait("the flow asks", func() bool { return len(flowMessages(w, res)) == 1 })
	var version int
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(), `SELECT version FROM conversations WHERE id = $1`, res).Scan(&version))
	w.admin.Extra = map[string]string{"If-Match": `"` + itoa(version) + `"`}
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+res+"/resolve", "").Code)
	w.admin.Extra = nil
	require.Equal(t, "stopped:closed", runState(w, res))
}

// TestFlows_TimeoutAndVersions covers the time limit of a question (the sweep queues the run
// and it ends without a message) and that a new version does not change runs under way.
func TestFlows_TimeoutAndVersions(t *testing.T) {
	w, flow := newFlowWorld(t)

	conv := w.write("cliente-1", "Hola")
	w.wait("the flow asks", func() bool { return len(flowMessages(w, conv)) == 1 })

	// A new version changes the question; the run under way keeps the first one.
	f := testkit.Decode[flowView](t, w.admin.Do(http.MethodGet, "/api/v1/flows/"+flow, ""), http.StatusOK)
	changed := testkit.Decode[flowView](t, w.admin.Do(http.MethodPatch, "/api/v1/flows/"+flow,
		`{"version":`+itoa(f.Version)+`,"name":"Bienvenida"}`), http.StatusOK)
	assert.Equal(t, "version_conflict", testkit.Code(t, w.admin.Do(http.MethodPatch, "/api/v1/flows/"+flow, `{"version":`+itoa(f.Version)+`,"name":"Otra"}`), http.StatusConflict))
	pub := testkit.Decode[struct {
		Number int `json:"number"`
	}](t, w.admin.Do(http.MethodPost, "/api/v1/flows/"+flow+"/publish", `{"version":`+itoa(changed.Version)+`}`), http.StatusOK)
	require.Equal(t, 2, pub.Number)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM flow_runs r JOIN flow_versions v ON v.id = r.version_id WHERE r.conversation_id = $1 AND v.number = 1`, conv))

	// The time of the question comes.
	w.e.Exec(`UPDATE flow_runs SET wait_until = now() - interval '1 minute' WHERE conversation_id = $1`, conv)
	w.e.Exec(`INSERT INTO river_job (kind, args, max_attempts) VALUES ('flows.sweep', '{}', 1)`)
	w.wait("no answer", func() bool { return runState(w, conv) == "completed:no_answer" })
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND status = 'open' AND flow_run_id IS NULL`, conv))
	require.Len(t, flowMessages(w, conv), 1)

	// A flow that ran is archived, not deleted.
	assert.Equal(t, "flow_has_runs", testkit.Code(t, w.admin.Do(http.MethodDelete, "/api/v1/flows/"+flow, ""), http.StatusConflict))
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPost, "/api/v1/flows/"+flow+"/archive", "").Code)
	next := w.write("cliente-2", "Hola")
	time.Sleep(2 * time.Second)
	require.Empty(t, flowMessages(w, next), "an archived flow does not start")
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM automation_runs r WHERE r.tenant_id = $1 AND r.details::text LIKE '%flow_not_published%'`, w.tenant))
}

// TestFlows_ManageAndTest covers the API of the builder: only managers, the problems of a
// draft, a publish refused with them, and Probar walking the draft without a channel.
func TestFlows_ManageAndTest(t *testing.T) {
	w := newAutomationWorld(t)
	assert.Equal(t, http.StatusForbidden, w.ana.Do(http.MethodGet, "/api/v1/flows", "").Code)

	f := testkit.Decode[flowView](t, w.admin.Do(http.MethodPost, "/api/v1/flows", `{"name":"Nuevo"}`), http.StatusCreated)
	require.Len(t, f.Problems, 1)
	assert.Equal(t, "exit_missing", f.Problems[0].Code)
	rec := w.admin.Do(http.MethodPost, "/api/v1/flows/"+f.ID+"/publish", `{"version":`+itoa(f.Version)+`}`)
	assert.Equal(t, "flow_not_publishable", testkit.Code(t, rec, http.StatusUnprocessableEntity))
	assert.Contains(t, rec.Body.String(), "nodes.start.next")
	assert.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, "/api/v1/flows/"+f.ID, "").Code)

	type testOut struct {
		Run      map[string]any `json:"run"`
		Messages []struct {
			Text    string `json:"text"`
			Options []struct {
				Title string `json:"title"`
			} `json:"options"`
		} `json:"messages"`
		Effects []struct {
			Kind   string `json:"kind"`
			Detail string `json:"detail"`
		} `json:"effects"`
	}
	step := testkit.Decode[testOut](t, w.admin.Do(http.MethodPost, "/api/v1/flows/test", `{"graph":`+menuFlow+`,"input":{"kind":"start"}}`), http.StatusOK)
	require.Len(t, step.Messages, 1)
	require.Len(t, step.Messages[0].Options, 2)
	require.Equal(t, "menu", step.Run["node_id"])
	run, _ := jsonOf(step.Run)
	step = testkit.Decode[testOut](t, w.admin.Do(http.MethodPost, "/api/v1/flows/test", `{"graph":`+menuFlow+`,"run":`+run+`,"input":{"kind":"answer","option":2}}`), http.StatusOK)
	require.Equal(t, "Gracias por escribir.", step.Messages[0].Text)
	require.Equal(t, "end", step.Effects[0].Kind)
	require.Equal(t, "completed", step.Run["state"])
	require.Zero(t, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1`, w.tenant), "Probar sends nothing")
}

// TestFlows_TwoRulesAtOnce: two rules that start flows in the same conversation leave one run.
func TestFlows_TwoRulesAtOnce(t *testing.T) {
	w, flow := newFlowWorld(t)
	w.rule(`{"name":"Otra vez","event":"conversation_created","conditions":{"match":"all","conditions":[]},"actions":[{"type":"start_flow","flow_id":"` + flow + `"}]}`)
	conv := w.write("cliente-1", "Hola")
	w.wait("the flow asks", func() bool { return len(flowMessages(w, conv)) == 1 })
	time.Sleep(2 * time.Second)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM flow_runs WHERE conversation_id = $1`, conv))
	require.Len(t, flowMessages(w, conv), 1)
}
