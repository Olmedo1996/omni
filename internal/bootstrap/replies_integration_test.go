//go:build integration

package bootstrap_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/simulator"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type replyBody struct {
	ID       string `json:"id"`
	Scope    string `json:"scope"`
	Shortcut string `json:"shortcut"`
	Version  int    `json:"version"`
}

type macroBody struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
}

type macroPreview struct {
	Applicable bool `json:"applicable"`
	Actions    []struct {
		Action struct {
			Body string `json:"body"`
		} `json:"action"`
		Missing []string `json:"missing_variables"`
		Problem *string  `json:"problem"`
	} `json:"actions"`
}

type macroApplication struct {
	Duplicate bool `json:"duplicate"`
	Results   []struct {
		Action  string `json:"action"`
		Outcome string `json:"outcome"`
	} `json:"results"`
}

// Spec 0024 end to end: who manages which replies, personal ones stay personal, macros are
// previewed and applied all or nothing, once per key, and a wrong one changes nothing.
func TestReplies_CannedRepliesAndMacrosEndToEnd(t *testing.T) {
	e := testkit.New(t)
	e.WithWorker()
	tenant, other := e.Company("Acme", nil), e.Company("Beta", nil)
	admin := e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	sup := e.Login(mustUser(e, "sup@example.com", tenant, "supervisor"))
	ana := e.Login(mustUser(e, "ana@example.com", tenant, "agent"))
	ben := e.Login(mustUser(e, "ben@example.com", tenant, "agent"))
	outsider := e.Login(mustUser(e, "out@example.com", other, "admin"))
	for _, c := range []*testkit.Client{admin, sup, ana, ben} {
		c.Activate(tenant)
	}
	outsider.Activate(other)

	// Shared replies: supervisors and admins manage them, agents only read them.
	require.Equal(t, http.StatusForbidden, ana.Do(http.MethodPost, "/api/v1/replies",
		`{"scope":"shared","shortcut":"horario","title":"Horario","body":"9 a 18"}`).Code)
	shared := testkit.Decode[replyBody](t, sup.Do(http.MethodPost, "/api/v1/replies",
		`{"scope":"shared","shortcut":"Horario","title":"Horario","body":"Hola {{contact.first_name}}, abrimos de 9 a 18."}`), http.StatusCreated)
	require.Equal(t, "horario", shared.Shortcut)
	require.Equal(t, "reply_shortcut_taken", testkit.Code(t, admin.Do(http.MethodPost, "/api/v1/replies",
		`{"scope":"shared","shortcut":"horario","title":"Otro","body":"x"}`), http.StatusConflict))
	require.Equal(t, "unknown_variable", testkit.Code(t, admin.Do(http.MethodPost, "/api/v1/replies",
		`{"scope":"shared","shortcut":"edad","title":"Edad","body":"{{contact.age}}"}`), http.StatusUnprocessableEntity))
	require.Equal(t, http.StatusForbidden, ana.Do(http.MethodPatch, "/api/v1/replies/"+shared.ID,
		`{"version":1,"shortcut":"horario","title":"Mío","body":"x"}`).Code)
	require.Equal(t, http.StatusForbidden, ana.Do(http.MethodDelete, "/api/v1/replies/"+shared.ID, "").Code)

	// A personal reply may reuse a shared shortcut; nobody else sees it, not even an admin.
	mine := testkit.Decode[replyBody](t, ana.Do(http.MethodPost, "/api/v1/replies",
		`{"scope":"personal","shortcut":"horario","title":"Mi horario","body":"Te escribo en un rato."}`), http.StatusCreated)
	require.Equal(t, "personal", mine.Scope)
	list := testkit.Decode[struct{ Items []replyBody }](t, ana.Do(http.MethodGet, "/api/v1/replies?q=hor", ""), http.StatusOK).Items
	require.Len(t, list, 2)
	require.Equal(t, mine.ID, list[0].ID, "the personal one first")
	for _, c := range []*testkit.Client{admin, ben} {
		items := testkit.Decode[struct{ Items []replyBody }](t, c.Do(http.MethodGet, "/api/v1/replies", ""), http.StatusOK).Items
		require.Len(t, items, 1)
		require.Equal(t, shared.ID, items[0].ID)
	}
	require.Equal(t, http.StatusNotFound, admin.Do(http.MethodDelete, "/api/v1/replies/"+mine.ID, "").Code)
	require.Empty(t, testkit.Decode[struct{ Items []replyBody }](t, outsider.Do(http.MethodGet, "/api/v1/replies", ""), http.StatusOK).Items)
	require.Equal(t, http.StatusNotFound, outsider.Do(http.MethodPatch, "/api/v1/replies/"+shared.ID,
		`{"version":1,"shortcut":"x","title":"x","body":"x"}`).Code)

	// Changes need the version that was read.
	testkit.Decode[replyBody](t, sup.Do(http.MethodPatch, "/api/v1/replies/"+shared.ID,
		`{"version":1,"shortcut":"horario","title":"Horario","body":"Hola {{contact.first_name}}, abrimos de 9 a 19."}`), http.StatusOK)
	require.Equal(t, "version_conflict", testkit.Code(t, admin.Do(http.MethodPatch, "/api/v1/replies/"+shared.ID,
		`{"version":1,"shortcut":"horario","title":"Viejo","body":"x"}`), http.StatusConflict))

	// Two creations of one shortcut at the same time: one wins.
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = sup.Do(http.MethodPost, "/api/v1/replies", `{"scope":"shared","shortcut":"gracias","title":"Gracias","body":"Gracias"}`).Code
		}()
	}
	wg.Wait()
	require.ElementsMatch(t, []int{http.StatusCreated, http.StatusConflict}, codes)

	// A conversation of a contact called Ana María López, in an inbox where everybody is.
	path := connectSimulator(t, admin, "sim-replies")
	srv := httptest.NewServer(e.Handler)
	defer srv.Close()
	sender := &simulator.Sender{URL: srv.URL + path, Secret: []byte(signingSecret)}
	_, err := sender.Send(context.Background(), []channels.InboundEvent{simulator.Message("ev-1", "ana-maria", "pm-1", "hola", time.Now().UTC())}, simulator.Plan{})
	require.NoError(t, err)
	waitFor(t, "conversation", func() bool { return e.Count(`SELECT count(*) FROM conversations WHERE tenant_id = $1`, tenant) == 1 })
	e.Exec(`UPDATE contacts SET name = 'Ana María López' WHERE tenant_id = $1`, tenant)
	conv := testkit.Decode[convList](t, admin.Do(http.MethodGet, "/api/v1/conversations", ""), http.StatusOK).Items[0]
	require.Equal(t, http.StatusOK, admin.Do(http.MethodPost, "/api/v1/inboxes/"+conv.InboxID+"/members",
		`{"user_ids":["`+ana.UserID.String()+`"]}`).Code)
	macroURL := func(m macroBody, action string) string {
		return "/api/v1/conversations/" + conv.ID + "/macros/" + m.ID + "/" + action
	}
	apply := func(c *testkit.Client, m macroBody, key string) *httptest.ResponseRecorder {
		return c.Do(http.MethodPost, macroURL(m, "apply"), `{"idempotency_key":"`+key+`","macro_version":`+strconv.Itoa(m.Version)+`}`)
	}
	outgoing := func() int {
		return e.Count(`SELECT count(*) FROM messages WHERE conversation_id = $1 AND direction = 'outgoing'`, conv.ID)
	}

	// A macro that would leave a hole in the text or assign to an outsider is not applied.
	broken := testkit.Decode[macroBody](t, admin.Do(http.MethodPost, "/api/v1/macros", `{"scope":"shared","name":"Roto","actions":[
		{"type":"add_tags","tags":["roto"]},
		{"type":"send_message","body":"Te escribimos a {{contact.email}}"}]}`), http.StatusCreated)
	p := testkit.Decode[macroPreview](t, admin.Do(http.MethodPost, macroURL(broken, "preview"), ""), http.StatusOK)
	require.False(t, p.Applicable)
	require.Equal(t, []string{"contact.email"}, p.Actions[1].Missing)
	require.Equal(t, "variable_missing", *p.Actions[1].Problem)
	rec := apply(admin, broken, "k-broken")
	require.Equal(t, "macro_not_applicable", testkit.Code(t, rec, http.StatusUnprocessableEntity))
	var problem struct {
		Errors []struct{ Field, Code string } `json:"errors"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &problem))
	require.Equal(t, []struct{ Field, Code string }{{"actions.1", "variable_missing"}}, problem.Errors)
	require.Zero(t, e.Count(`SELECT count(*) FROM conversation_tags WHERE conversation_id = $1`, conv.ID), "nothing applied")
	require.Zero(t, outgoing())
	require.Equal(t, "invalid_action", testkit.Code(t, admin.Do(http.MethodPost, "/api/v1/macros",
		`{"scope":"shared","name":"Fuera","actions":[{"type":"assign","to":"user","user_id":"`+outsider.UserID.String()+`"}]}`), http.StatusUnprocessableEntity))

	// The good one: answer, tag and resolve, all at once.
	m := testkit.Decode[macroBody](t, admin.Do(http.MethodPost, "/api/v1/macros", `{"scope":"shared","name":"Cerrar envío","actions":[
		{"type":"send_message","body":"Hola {{contact.first_name}}, ya salió tu pedido."},
		{"type":"add_tags","tags":["Envío"]},
		{"type":"set_priority","priority":"none"},
		{"type":"resolve"}]}`), http.StatusCreated)
	p = testkit.Decode[macroPreview](t, ana.Do(http.MethodPost, macroURL(m, "preview"), ""), http.StatusOK)
	require.True(t, p.Applicable)
	require.Equal(t, "Hola Ana, ya salió tu pedido.", p.Actions[0].Action.Body)
	require.Zero(t, outgoing(), "a preview changes nothing")

	// Stale version after an edit.
	require.Equal(t, "macro_changed", testkit.Code(t, apply(admin, macroBody{ID: m.ID, Version: 7}, "k-stale"), http.StatusConflict))

	// Five clicks at once with one key: one application, one message.
	results := make([]*httptest.ResponseRecorder, 5)
	for i := range results {
		wg.Add(1)
		go func() { defer wg.Done(); results[i] = apply(admin, m, "k-1") }()
	}
	wg.Wait()
	dups := 0
	for _, r := range results {
		a := testkit.Decode[macroApplication](t, r, http.StatusOK)
		require.Len(t, a.Results, 4)
		if a.Duplicate {
			dups++
		}
	}
	require.Equal(t, 4, dups)
	require.Equal(t, 1, outgoing())
	require.Equal(t, 1, e.Count(`SELECT count(*) FROM conversation_tags WHERE conversation_id = $1 AND tag = 'envío'`, conv.ID))
	require.Equal(t, 1, e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND status = 'resolved'`, conv.ID))
	require.Equal(t, 1, e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'macro_applied' AND target_id = $2`, conv.ID, m.ID))
	first := testkit.Decode[macroApplication](t, apply(admin, m, "k-1"), http.StatusOK)
	require.True(t, first.Duplicate)
	require.Equal(t, "unchanged", first.Results[2].Outcome, "the priority was already none")
	require.Equal(t, "idempotency_key_reused", testkit.Code(t, apply(ana, m, "k-1"), http.StatusConflict))

	// On the resolved conversation the message cannot go out: nothing else is applied.
	rec = apply(admin, m, "k-2")
	require.Equal(t, "macro_not_applicable", testkit.Code(t, rec, http.StatusUnprocessableEntity))
	require.Equal(t, 1, outgoing())

	// Another company sees neither the macro nor the conversation.
	require.Equal(t, http.StatusNotFound, outsider.Do(http.MethodGet, "/api/v1/macros/"+m.ID, "").Code)
	require.Equal(t, http.StatusNotFound, apply(outsider, m, "k-out").Code)
}
