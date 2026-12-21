//go:build integration

package bootstrap_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

type attrDef struct {
	ID      string `json:"id"`
	Key     string `json:"key"`
	Type    string `json:"type"`
	Version int    `json:"version"`
	Options []struct {
		ID    string `json:"id"`
		Label string `json:"label"`
	} `json:"options"`
}

type withAttrs struct {
	ID               string         `json:"id"`
	CustomAttributes map[string]any `json:"custom_attributes"`
}

func (w *mergeEnv) createAttr(body string) attrDef {
	w.t.Helper()
	return testkit.Decode[attrDef](w.t, w.admin.Do(http.MethodPost, "/api/v1/attributes", body), http.StatusCreated)
}

func (w *mergeEnv) conversationOf(contact string) string {
	w.t.Helper()
	var id string
	require.NoError(w.t, w.e.DB.Pool.QueryRow(context.Background(), `SELECT id::text FROM conversations WHERE contact_id = $1 ORDER BY created_at DESC LIMIT 1`, contact).Scan(&id))
	return id
}

// TestAttributes_DefinitionsAndValues covers spec 0038 §4 and §5: admins define attributes,
// anybody fills them, the server checks every value and the history names the keys.
func TestAttributes_DefinitionsAndValues(t *testing.T) {
	w := newMergeEnv(t)
	order := w.createAttr(`{"model":"conversation","key":"order_id","name":"Número de pedido","type":"text"}`)
	plan := w.createAttr(`{"model":"contact","key":"plan","name":"Plan","type":"list","options":["Básico","Pro"]}`)
	w.createAttr(`{"model":"contact","key":"seats","name":"Puestos","type":"number"}`)
	require.Len(t, plan.Options, 2)
	pro := plan.Options[1].ID

	// Only admins define them; keys are unique per model and never a standard field.
	require.Equal(t, "forbidden", testkit.Code(t, w.agent.Do(http.MethodPost, "/api/v1/attributes", `{"model":"contact","key":"x","name":"X","type":"text"}`), http.StatusForbidden))
	require.Equal(t, "attribute_key_taken", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/attributes", `{"model":"contact","key":"plan","name":"Otro","type":"text"}`), http.StatusConflict))
	require.Equal(t, "reserved_attribute_key", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/attributes", `{"model":"conversation","key":"status","name":"Estado","type":"text"}`), http.StatusUnprocessableEntity))
	w.createAttr(`{"model":"conversation","key":"plan","name":"Plan","type":"text"}`) // the same key in the other model is fine
	list := testkit.Decode[struct {
		Items []attrDef `json:"items"`
	}](t, w.agent.Do(http.MethodGet, "/api/v1/attributes?model=contact", ""), http.StatusOK)
	require.Len(t, list.Items, 2, "everybody reads the definitions")

	contact := w.message("ana")
	conv := w.conversationOf(contact)

	// An agent fills them in (conversations of the inboxes the admin sees); a bad value says which key.
	got := testkit.Decode[withAttrs](t, w.admin.Do(http.MethodPatch, "/api/v1/conversations/"+conv+"/attributes", `{"set":{"order_id":"A-1234"}}`), http.StatusOK)
	require.Equal(t, map[string]any{"order_id": "A-1234"}, got.CustomAttributes)
	rec := w.agent.Do(http.MethodPatch, "/api/v1/contacts/"+contact+"/attributes", `{"set":{"plan":3}}`)
	require.Equal(t, "invalid_attribute_value", testkit.Code(t, rec, http.StatusUnprocessableEntity))
	require.Contains(t, rec.Body.String(), `"field":"plan"`)
	require.Equal(t, "unknown_attribute", testkit.Code(t, w.agent.Do(http.MethodPatch, "/api/v1/contacts/"+contact+"/attributes", `{"set":{"nope":"x"}}`), http.StatusUnprocessableEntity))
	c := testkit.Decode[withAttrs](t, w.agent.Do(http.MethodPatch, "/api/v1/contacts/"+contact+"/attributes", `{"set":{"plan":"`+pro+`","seats":123456789012345}}`), http.StatusOK)
	require.Equal(t, pro, c.CustomAttributes["plan"])
	require.Equal(t, json.Number("123456789012345"), mustNumber(t, w.agent.Do(http.MethodGet, "/api/v1/contacts/"+contact, "").Body.Bytes(), "seats"), "fifteen digits stay exact")

	// The same values again change nothing; an empty value removes the key.
	before := w.e.Count(`SELECT count(*) FROM contact_events WHERE contact_id = $1 AND kind = 'attributes_changed'`, contact)
	require.Equal(t, http.StatusOK, w.agent.Do(http.MethodPatch, "/api/v1/contacts/"+contact+"/attributes", `{"set":{"plan":"`+pro+`"}}`).Code)
	require.Equal(t, before, w.e.Count(`SELECT count(*) FROM contact_events WHERE contact_id = $1 AND kind = 'attributes_changed'`, contact))
	c = testkit.Decode[withAttrs](t, w.agent.Do(http.MethodPatch, "/api/v1/contacts/"+contact+"/attributes", `{"set":{"seats":""}}`), http.StatusOK)
	require.NotContains(t, c.CustomAttributes, "seats")
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM contact_events WHERE contact_id = $1 AND kind = 'attributes_changed' AND fields = ARRAY['seats']`, contact))

	// The timeline of the conversation names the key, never the value.
	evs := testkit.Decode[struct {
		Items []struct {
			Kind   string   `json:"kind"`
			Fields []string `json:"fields"`
		} `json:"items"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv+"/events", ""), http.StatusOK)
	found := false
	for _, e := range evs.Items {
		if e.Kind == "attributes_changed" {
			require.Equal(t, []string{"order_id"}, e.Fields)
			found = true
		}
	}
	require.True(t, found)
	require.NotContains(t, w.e.Logs.String(), "A-1234", "values are never logged")

	// An option in use cannot be removed; renaming it changes no value.
	rec = w.admin.Do(http.MethodPatch, "/api/v1/attributes/"+plan.ID, `{"version":`+strconv.Itoa(plan.Version)+`,"options":[{"id":"`+plan.Options[0].ID+`","label":"Básico"}]}`)
	require.Equal(t, "attribute_option_in_use", testkit.Code(t, rec, http.StatusConflict))
	require.Contains(t, rec.Body.String(), `"count":"1"`)
	renamed := testkit.Decode[attrDef](t, w.admin.Do(http.MethodPatch, "/api/v1/attributes/"+plan.ID,
		`{"version":`+strconv.Itoa(plan.Version)+`,"options":[{"id":"`+plan.Options[0].ID+`","label":"Básico"},{"id":"`+pro+`","label":"Profesional"}]}`), http.StatusOK)
	require.Equal(t, "Profesional", renamed.Options[1].Label)
	require.Equal(t, "version_conflict", testkit.Code(t, w.admin.Do(http.MethodPatch, "/api/v1/attributes/"+plan.ID, `{"version":`+strconv.Itoa(plan.Version)+`,"name":"X"}`), http.StatusConflict))
	require.Equal(t, pro, w.get2(contact)["plan"])

	// Deleting a definition says how many values go, removes them in the background and refuses
	// the key meanwhile.
	usage := testkit.Decode[struct {
		Count int `json:"count"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/attributes/"+order.ID+"/usage", ""), http.StatusOK)
	require.Equal(t, 1, usage.Count)
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, "/api/v1/attributes/"+order.ID, "").Code)
	require.Equal(t, "unknown_attribute", testkit.Code(t, w.admin.Do(http.MethodPatch, "/api/v1/conversations/"+conv+"/attributes", `{"set":{"order_id":"B"}}`), http.StatusUnprocessableEntity))
	purged := assert.Eventually(t, func() bool {
		return w.e.Count(`SELECT count(*) FROM conversations WHERE custom_attributes ? 'order_id'`) == 0
	}, 20*time.Second, 50*time.Millisecond, "values purged")
	if !purged {
		w.dumpJobs("attributes.%")
		t.FailNow()
	}
	w.createAttr(`{"model":"conversation","key":"order_id","name":"Pedido","type":"number"}`)

	// Erasing a contact removes its values.
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodPost, "/api/v1/contacts/"+contact+"/erase", `{"confirm":true}`).Code)
	require.Zero(t, w.e.Count(`SELECT count(*) FROM contacts WHERE id = $1 AND custom_attributes <> '{}'`, contact))
}

func (w *mergeEnv) get2(contact string) map[string]any {
	w.t.Helper()
	return testkit.Decode[withAttrs](w.t, w.agent.Do(http.MethodGet, "/api/v1/contacts/"+contact, ""), http.StatusOK).CustomAttributes
}

func mustNumber(t *testing.T, body []byte, key string) json.Number {
	t.Helper()
	var v struct {
		CustomAttributes map[string]json.RawMessage `json:"custom_attributes"`
	}
	require.NoError(t, json.Unmarshal(body, &v))
	return json.Number(v.CustomAttributes[key])
}

// TestAttributes_ConcurrentChangesKeepBoth: two people changing different attributes of the same
// conversation at the same time both win (spec 0038 §6).
func TestAttributes_ConcurrentChangesKeepBoth(t *testing.T) {
	w := newMergeEnv(t)
	w.createAttr(`{"model":"conversation","key":"a","name":"A","type":"text"}`)
	w.createAttr(`{"model":"conversation","key":"b","name":"B","type":"checkbox"}`)
	conv := w.conversationOf(w.message("carla"))
	other := w.e.Login(mustUser(w.e, "admin2@example.com", w.tenant, "admin"))
	other.Activate(w.tenant)
	for round := range 5 {
		var wg sync.WaitGroup
		codes := make([]int, 2)
		for i, body := range []string{`{"set":{"a":"v` + strconv.Itoa(round) + `"}}`, `{"set":{"b":` + strconv.FormatBool(round%2 == 0) + `}}`} {
			wg.Add(1)
			go func(i int, c *testkit.Client, body string) {
				defer wg.Done()
				codes[i] = c.Do(http.MethodPatch, "/api/v1/conversations/"+conv+"/attributes", body).Code
			}(i, []*testkit.Client{w.admin, other}[i], body)
		}
		wg.Wait()
		require.Equal(t, []int{http.StatusOK, http.StatusOK}, codes)
		got := testkit.Decode[withAttrs](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv, ""), http.StatusOK)
		require.Equal(t, "v"+strconv.Itoa(round), got.CustomAttributes["a"])
		require.Equal(t, round%2 == 0, got.CustomAttributes["b"])
	}
}

// TestAttributes_MergeFillsAndUndoRestores: the kept contact takes the values it lacks and
// undoing the merge gives back what it had (spec 0038 §5.9).
func TestAttributes_MergeFillsAndUndoRestores(t *testing.T) {
	w := newMergeEnv(t)
	w.createAttr(`{"model":"contact","key":"city","name":"Ciudad","type":"text"}`)
	w.createAttr(`{"model":"contact","key":"vip","name":"VIP","type":"checkbox"}`)
	ana := w.message("ana-m")
	bob := w.message("bob-m")
	w.resolveAll(ana)
	w.resolveAll(bob)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPatch, "/api/v1/contacts/"+ana+"/attributes", `{"set":{"city":"Asunción"}}`).Code)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPatch, "/api/v1/contacts/"+bob+"/attributes", `{"set":{"city":"Lima","vip":true}}`).Code)

	kept := testkit.Decode[withAttrs](t, w.merge(w.admin, w.get(w.admin, ana), w.get(w.admin, bob), `{"name":"kept","email":"kept","phone":"kept"}`), http.StatusOK)
	require.Equal(t, map[string]any{"city": "Asunción", "vip": true}, kept.CustomAttributes, "its own value stays, the empty one is filled")

	merges := testkit.Decode[struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/contacts/"+ana+"/merges", ""), http.StatusOK)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPost, "/api/v1/contacts/"+ana+"/merges/"+merges.Items[0].ID+"/undo", "").Code)
	require.Equal(t, map[string]any{"city": "Asunción"}, w.get2(ana))
	require.Equal(t, map[string]any{"city": "Lima", "vip": true}, w.get2(bob))
}

type listed struct {
	Items []struct {
		ID string `json:"id"`
	} `json:"items"`
}

func ids(l listed) []string {
	out := make([]string, len(l.Items))
	for i, it := range l.Items {
		out[i] = it.ID
	}
	return out
}

// TestAttributes_FilterAndViews covers the filter of the lists and saved views (spec 0038 §4,
// §12): conditions on different fields all hold, values of one are alternatives, a shared view
// never widens what a person sees.
func TestAttributes_FilterAndViews(t *testing.T) {
	w := newMergeEnv(t)
	plan := w.createAttr(`{"model":"contact","key":"plan","name":"Plan","type":"list","options":["Básico","Pro"]}`)
	w.createAttr(`{"model":"conversation","key":"order_id","name":"Pedido","type":"text"}`)
	w.createAttr(`{"model":"conversation","key":"amount","name":"Monto","type":"number"}`)
	basic, pro := plan.Options[0].ID, plan.Options[1].ID

	type who struct{ contact, conv string }
	mk := func(ref, planID, priority, order string, amount int) who {
		c := w.message(ref)
		conv := w.conversationOf(c)
		require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPatch, "/api/v1/contacts/"+c+"/attributes", `{"set":{"plan":"`+planID+`"}}`).Code)
		require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPatch, "/api/v1/conversations/"+conv+"/attributes",
			`{"set":{"order_id":"`+order+`","amount":`+strconv.Itoa(amount)+`}}`).Code)
		w.e.Exec(`UPDATE conversations SET priority = $2 WHERE id = $1`, conv, priority)
		return who{c, conv}
	}
	ana := mk("f-ana", pro, "high", "A-100", 50)
	bob := mk("f-bob", basic, "high", "B-200", 500)
	carla := mk("f-carla", pro, "urgent", "C-300", 5000)
	dave := mk("f-dave", pro, "low", "D-400", 7)

	list := func(c *testkit.Client, filter string) listed {
		t.Helper()
		return testkit.Decode[listed](t, c.Do(http.MethodGet, "/api/v1/conversations?filter="+url.QueryEscape(filter), ""), http.StatusOK)
	}
	f := `{"conditions":[{"field":"contact.attr.plan","op":"is","values":["` + pro + `"]},{"field":"priority","op":"is","values":["high","urgent"]}]}`
	require.ElementsMatch(t, []string{ana.conv, carla.conv}, ids(list(w.admin, f)))
	require.ElementsMatch(t, []string{carla.conv, bob.conv}, ids(list(w.admin, `{"conditions":[{"field":"attr.amount","op":"gt","values":["100"]}]}`)))
	require.ElementsMatch(t, []string{ana.conv}, ids(list(w.admin, `{"conditions":[{"field":"attr.order_id","op":"contains","values":["a-1"]}]}`)))
	require.ElementsMatch(t, []string{dave.conv}, ids(list(w.admin, `{"conditions":[{"field":"priority","op":"is_not","values":["high","urgent"]}]}`)))
	require.Empty(t, ids(list(w.admin, `{"conditions":[{"field":"assignee","op":"is_not","values":["none"]}]}`)), "nobody is assigned")

	// A condition on an attribute that no longer exists is left out, as a saved view may still name one.
	all := testkit.Decode[listed](t, w.admin.Do(http.MethodGet, "/api/v1/conversations", ""), http.StatusOK)
	require.ElementsMatch(t, ids(all), ids(list(w.admin, `{"conditions":[{"field":"attr.nope","op":"set"}]}`)))
	rec := w.admin.Do(http.MethodGet, "/api/v1/conversations?filter="+url.QueryEscape(`{"conditions":[{"field":"nope","op":"set"}]}`), "")
	require.Equal(t, "invalid_filter", testkit.Code(t, rec, http.StatusUnprocessableEntity))
	require.Contains(t, rec.Body.String(), `filter.conditions.0`)
	require.Equal(t, "invalid_filter", testkit.Code(t, w.admin.Do(http.MethodGet, "/api/v1/conversations?filter="+url.QueryEscape(`{"conditions":[{"field":"priority","op":"gt","values":["1"]}]}`), ""), http.StatusUnprocessableEntity))
	require.Equal(t, "invalid_filter", testkit.Code(t, w.admin.Do(http.MethodGet, "/api/v1/conversations?filter=nope", ""), http.StatusUnprocessableEntity))

	// The contacts list takes the same filter on its own fields.
	contacts := testkit.Decode[listed](t, w.agent.Do(http.MethodGet, "/api/v1/contacts?sort=recent&filter="+url.QueryEscape(`{"conditions":[{"field":"attr.plan","op":"is","values":["`+basic+`"]}]}`), ""), http.StatusOK)
	require.Equal(t, []string{bob.contact}, ids(contacts))
	byName := testkit.Decode[listed](t, w.agent.Do(http.MethodGet, "/api/v1/contacts?filter="+url.QueryEscape(`{"conditions":[{"field":"attr.plan","op":"is","values":["`+pro+`"]},{"field":"channel","op":"is","values":["simulator"]}]}`), ""), http.StatusOK)
	require.ElementsMatch(t, []string{ana.contact, carla.contact, dave.contact}, ids(byName))

	// Views: personal for anybody, shared only by admins, and never wider than the person's inboxes.
	type view struct {
		ID     string `json:"id"`
		Shared bool   `json:"shared"`
	}
	body := func(name string, shared bool) string {
		return `{"type":"conversation","name":"` + name + `","shared":` + strconv.FormatBool(shared) + `,"filter":` + f + `}`
	}
	mine := testkit.Decode[view](t, w.agent.Do(http.MethodPost, "/api/v1/views", body("Pro urgentes", false)), http.StatusCreated)
	require.False(t, mine.Shared)
	require.Equal(t, "forbidden", testkit.Code(t, w.agent.Do(http.MethodPost, "/api/v1/views", body("Para todos", true)), http.StatusForbidden))
	shared := testkit.Decode[view](t, w.admin.Do(http.MethodPost, "/api/v1/views", body("Pro urgentes", true)), http.StatusCreated)
	require.Equal(t, "view_name_taken", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/views", body("pro URGENTES", true)), http.StatusConflict))
	adminOwn := testkit.Decode[view](t, w.admin.Do(http.MethodPost, "/api/v1/views", body("Mía", false)), http.StatusCreated)

	agentViews := testkit.Decode[listed](t, w.agent.Do(http.MethodGet, "/api/v1/views?type=conversation", ""), http.StatusOK)
	require.Equal(t, []string{shared.ID, mine.ID}, ids(agentViews), "shared first, then the person's own")
	require.Equal(t, "forbidden", testkit.Code(t, w.agent.Do(http.MethodDelete, "/api/v1/views/"+shared.ID, ""), http.StatusForbidden))
	require.Equal(t, "not_found", testkit.Code(t, w.agent.Do(http.MethodPatch, "/api/v1/views/"+adminOwn.ID, `{"name":"X"}`), http.StatusNotFound))
	require.Equal(t, http.StatusOK, w.agent.Do(http.MethodPatch, "/api/v1/views/"+mine.ID, `{"name":"Renombrada"}`).Code)
	require.Equal(t, http.StatusNoContent, w.agent.Do(http.MethodDelete, "/api/v1/views/"+mine.ID, "").Code)

	// The agent sees no inbox here: the shared filter shows them nothing.
	require.Empty(t, ids(list(w.agent, f)))
}

// dumpJobs logs the warnings of the run and the jobs of a kind, to see why one did not finish.
// Spec 0038 §5.5: a conversation that another transaction holds while the values are removed
// still loses the value once it is free; the removal waits for it instead of skipping it.
func TestAttributes_PurgeWaitsForBusyRows(t *testing.T) {
	w := newMergeEnv(t)
	order := w.createAttr(`{"model":"conversation","key":"order_id","name":"Pedido","type":"text"}`)
	conv := w.conversationOf(w.message("ana"))
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPatch, "/api/v1/conversations/"+conv+"/attributes", `{"set":{"order_id":"A-1"}}`).Code)

	ctx := context.Background()
	busy, err := w.e.DB.Pool.Begin(ctx)
	require.NoError(t, err)
	_, err = busy.Exec(ctx, `SELECT 1 FROM conversations WHERE id = $1 FOR UPDATE`, conv)
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, "/api/v1/attributes/"+order.ID, "").Code)
	time.Sleep(500 * time.Millisecond) // the removal reaches the busy row meanwhile
	require.NoError(t, busy.Commit(ctx))

	purged := assert.Eventually(t, func() bool {
		return w.e.Count(`SELECT count(*) FROM conversations WHERE custom_attributes ? 'order_id'`) == 0
	}, 20*time.Second, 50*time.Millisecond, "values purged")
	if !purged {
		w.dumpJobs("attributes.%")
		t.FailNow()
	}
}

func (w *mergeEnv) dumpJobs(kind string) {
	for _, l := range strings.Split(w.e.Logs.String(), "\n") {
		if strings.Contains(l, `"level":"WARN"`) || strings.Contains(l, `"level":"ERROR"`) {
			w.e.T.Log(l)
		}
	}
	rows, err := w.e.DB.Pool.Query(context.Background(), `SELECT state, attempt, coalesce(array_to_string(errors::text[], ' | '), '') FROM river_job WHERE kind LIKE $1 ORDER BY id`, kind)
	if err != nil {
		w.e.T.Logf("jobs: %v", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var state, errs string
		var attempt int
		_ = rows.Scan(&state, &attempt, &errs)
		w.e.T.Logf("job %s attempt %d %s", state, attempt, errs)
	}
}
