//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/simulator"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type bulkResult struct {
	OperationID string `json:"operation_id"`
	Duplicate   bool   `json:"duplicate"`
	Summary     struct {
		Changed      int `json:"changed"`
		Unchanged    int `json:"unchanged"`
		Failed       int `json:"failed"`
		NotProcessed int `json:"not_processed"`
	} `json:"summary"`
	Items []struct {
		Outcome        string  `json:"outcome"`
		Reason         *string `json:"reason"`
		Detail         *string `json:"detail"`
	} `json:"items"`
}

func bulkBody(key string, ids []string, action string) string {
	return `{"idempotency_key":"` + key + `","conversation_ids":["` + strings.Join(ids, `","`) + `"],"action":` + action + `}`
}

// conversationsFrom makes one conversation per contact through the simulator and returns
// their ids in the order of the contacts.
func conversationsFrom(t *testing.T, e *testkit.Env, admin *testkit.Client, tenant uuid.UUID, account string, contacts ...string) []string {
	t.Helper()
	path := connectSimulator(t, admin, account)
	srv := httptest.NewServer(e.Handler)
	defer srv.Close()
	sender := &simulator.Sender{URL: srv.URL + path, Secret: []byte(signingSecret)}
	before := e.Count(`SELECT count(*) FROM conversations WHERE tenant_id = $1`, tenant)
	for i, c := range contacts {
		n := strconv.Itoa(i)
		_, err := sender.Send(context.Background(), []channels.InboundEvent{
			simulator.Message("ev-"+account+n, c, "pm-"+account+n, "hola", time.Now().UTC()),
		}, simulator.Plan{})
		require.NoError(t, err)
		waitFor(t, "conversation "+c, func() bool {
			return e.Count(`SELECT count(*) FROM conversations WHERE tenant_id = $1`, tenant) == before+i+1
		})
	}
	ids := make([]string, len(contacts))
	for i, c := range contacts {
		var id uuid.UUID
		require.NoError(t, e.DB.Pool.QueryRow(context.Background(), `SELECT cv.id FROM conversations cv
			JOIN contact_identities ci ON ci.contact_id = cv.contact_id AND ci.tenant_id = cv.tenant_id
			WHERE cv.tenant_id = $1 AND ci.external_id = $2`, tenant, c).Scan(&id))
		ids[i] = id.String()
	}
	return ids
}

// Spec 0026 end to end: one action on several conversations, each with its own outcome and
// the same rules as one by one; a retry with the key applies nothing twice; a conversation
// of another company is not_found; macros are all or nothing per conversation.
func TestBulk_ActionsEndToEnd(t *testing.T) {
	e := testkit.New(t)
	e.WithWorker()
	tenant, other := e.Company("Acme", nil), e.Company("Beta", nil)
	admin := e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	sup := e.Login(mustUser(e, "sup@example.com", tenant, "supervisor"))
	ana := e.Login(mustUser(e, "ana@example.com", tenant, "agent"))
	outsider := e.Login(mustUser(e, "out@example.com", other, "admin"))
	for _, c := range []*testkit.Client{admin, sup, ana} {
		c.Activate(tenant)
	}
	outsider.Activate(other)

	ids := conversationsFrom(t, e, admin, tenant, "sim-bulk", "c-1", "c-2", "c-3", "c-4")
	foreign := conversationsFrom(t, e, outsider, other, "sim-bulk-out", "x-1")[0]
	var inbox string
	require.NoError(t, e.DB.Pool.QueryRow(context.Background(),
		`SELECT inbox_id::text FROM conversations WHERE id = $1`, ids[0]).Scan(&inbox))
	require.Equal(t, http.StatusOK, admin.Do(http.MethodPost, "/api/v1/inboxes/"+inbox+"/members",
		`{"user_ids":["`+ana.UserID.String()+`","`+sup.UserID.String()+`"]}`).Code)
	bulk := func(c *testkit.Client, key string, list []string, action string) *httptest.ResponseRecorder {
		return c.Do(http.MethodPost, "/api/v1/conversations/bulk", bulkBody(key, list, action))
	}
	events := func(kind string) int {
		return e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1 AND kind = $2`, tenant, kind)
	}

	// Resolve three and one of another company: three changed, the foreign one not_found.
	resolveBody := append(ids[:3:3], foreign)
	r := testkit.Decode[bulkResult](t, bulk(sup, "k-resolve", resolveBody, `{"type":"resolve"}`), http.StatusOK)
	require.False(t, r.Duplicate)
	require.Equal(t, 3, r.Summary.Changed, "%+v", r.Items)
	require.Equal(t, 1, r.Summary.Failed)
	require.Len(t, r.Items, 4, "one per conversation, in the order of the request")
	require.Equal(t, "not_found", *r.Items[3].Reason)
	require.Equal(t, 3, events("resolved"))
	require.Equal(t, 1, e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND status = 'open'`, foreign), "the other company's is untouched")

	// The same key and body again: the stored outcomes, nothing twice.
	again := testkit.Decode[bulkResult](t, bulk(sup, "k-resolve", resolveBody, `{"type":"resolve"}`), http.StatusOK)
	require.True(t, again.Duplicate)
	require.Equal(t, r.OperationID, again.OperationID)
	require.Equal(t, 3, again.Summary.Changed)
	require.Equal(t, 3, events("resolved"))
	require.Equal(t, "idempotency_key_reused", testkit.Code(t, bulk(sup, "k-resolve", ids, `{"type":"resolve"}`), http.StatusConflict))
	require.Equal(t, "idempotency_key_reused", testkit.Code(t, bulk(admin, "k-resolve", resolveBody, `{"type":"resolve"}`), http.StatusConflict))

	// Resolving again: the three were resolved already, the fourth changes.
	r = testkit.Decode[bulkResult](t, bulk(sup, "k-resolve-2", ids, `{"type":"resolve"}`), http.StatusOK)
	require.Equal(t, 3, r.Summary.Unchanged)
	require.Equal(t, 1, r.Summary.Changed)

	// Five clicks at once with one key: each conversation reopens once.
	var wg sync.WaitGroup
	results := make([]*httptest.ResponseRecorder, 5)
	for i := range results {
		wg.Add(1)
		go func() { defer wg.Done(); results[i] = bulk(sup, "k-reopen", ids, `{"type":"reopen"}`) }()
	}
	wg.Wait()
	for _, rec := range results {
		res := testkit.Decode[bulkResult](t, rec, http.StatusOK)
		require.Equal(t, 4, res.Summary.Changed)
	}
	require.Equal(t, 4, events("reopened"))

	// Two supervisors resolve the same ones at once: each conversation is resolved once and
	// the second operation sees it done.
	pair := make([]bulkResult, 2)
	for i, c := range []*testkit.Client{sup, admin} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			pair[i] = testkit.Decode[bulkResult](t, bulk(c, "k-both-"+strconv.Itoa(i), ids, `{"type":"resolve"}`), http.StatusOK)
		}()
	}
	wg.Wait()
	require.Equal(t, 4, pair[0].Summary.Changed+pair[1].Summary.Changed)
	require.Equal(t, 4, pair[0].Summary.Unchanged+pair[1].Summary.Unchanged)
	require.Equal(t, 8, events("resolved"))
	r = testkit.Decode[bulkResult](t, bulk(sup, "k-reopen-2", ids, `{"type":"reopen"}`), http.StatusOK)
	require.Equal(t, 4, r.Summary.Changed)

	// Assign: a member gets them; someone who is not in the inbox cannot own one.
	r = testkit.Decode[bulkResult](t, bulk(sup, "k-assign", ids[:2], `{"type":"assign","user_id":"`+ana.UserID.String()+`"}`), http.StatusOK)
	require.Equal(t, 2, r.Summary.Changed)
	r = testkit.Decode[bulkResult](t, bulk(sup, "k-assign-out", ids[2:3], `{"type":"assign","user_id":"`+outsider.UserID.String()+`"}`), http.StatusOK)
	require.Equal(t, "not_inbox_member", *r.Items[0].Reason)

	// An agent only hands over her own: her conversation changes, the unowned one of the
	// queue is not hers to give.
	r = testkit.Decode[bulkResult](t, bulk(ana, "k-ana", []string{ids[0], ids[3]}, `{"type":"assign","user_id":"`+sup.UserID.String()+`"}`), http.StatusOK)
	require.Equal(t, "changed", r.Items[0].Outcome)
	require.Equal(t, "not_owner", *r.Items[1].Reason)
	r = testkit.Decode[bulkResult](t, bulk(ana, "k-ana-me", ids[2:4], `{"type":"assign","user_id":"`+ana.UserID.String()+`"}`), http.StatusOK)
	require.Equal(t, 2, r.Summary.Changed, "an agent takes unowned ones for herself")

	// Tags and priority: changed once, then unchanged.
	r = testkit.Decode[bulkResult](t, bulk(sup, "k-tags", ids, `{"type":"add_tags","tags":["Envío"]}`), http.StatusOK)
	require.Equal(t, 4, r.Summary.Changed)
	r = testkit.Decode[bulkResult](t, bulk(sup, "k-tags-2", ids, `{"type":"add_tags","tags":["envío"]}`), http.StatusOK)
	require.Equal(t, 4, r.Summary.Unchanged)
	require.Equal(t, 4, e.Count(`SELECT count(*) FROM conversation_tags WHERE tenant_id = $1 AND tag = 'envío'`, tenant))
	r = testkit.Decode[bulkResult](t, bulk(sup, "k-prio", ids, `{"type":"set_priority","priority":"high"}`), http.StatusOK)
	require.Equal(t, 4, r.Summary.Changed)
	r = testkit.Decode[bulkResult](t, bulk(sup, "k-untag", ids[:1], `{"type":"remove_tags","tags":["envío"]}`), http.StatusOK)
	require.Equal(t, 1, r.Summary.Changed)

	// Macros: the chosen version or 409; per conversation all or nothing.
	m := testkit.Decode[macroBody](t, admin.Do(http.MethodPost, "/api/v1/macros", `{"scope":"shared","name":"VIP","actions":[
		{"type":"add_tags","tags":["vip"]},{"type":"set_priority","priority":"urgent"}]}`), http.StatusCreated)
	macro := func(id string, v int) string {
		return `{"type":"apply_macro","macro_id":"` + id + `","macro_version":` + strconv.Itoa(v) + `}`
	}
	require.Equal(t, "macro_changed", testkit.Code(t, bulk(sup, "k-m-old", ids, macro(m.ID, 9)), http.StatusConflict))
	require.Equal(t, http.StatusNotFound, bulk(sup, "k-m-none", ids, macro(uuid.NewString(), 1)).Code)
	r = testkit.Decode[bulkResult](t, bulk(sup, "k-m", ids, macro(m.ID, m.Version)), http.StatusOK)
	require.Equal(t, 4, r.Summary.Changed)
	require.Equal(t, 4, e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1 AND kind = 'macro_applied' AND target_id = $2`, tenant, m.ID))
	broken := testkit.Decode[macroBody](t, admin.Do(http.MethodPost, "/api/v1/macros", `{"scope":"shared","name":"Roto","actions":[
		{"type":"add_tags","tags":["roto"]},{"type":"send_message","body":"Te escribimos a {{contact.email}}"}]}`), http.StatusCreated)
	r = testkit.Decode[bulkResult](t, bulk(sup, "k-broken", ids[:2], macro(broken.ID, broken.Version)), http.StatusOK)
	require.Equal(t, 2, r.Summary.Failed)
	require.Equal(t, "macro_not_applicable", *r.Items[0].Reason)
	require.Equal(t, "variable_missing", *r.Items[0].Detail)
	require.Zero(t, e.Count(`SELECT count(*) FROM conversation_tags WHERE tenant_id = $1 AND tag = 'roto'`, tenant), "nothing applied")

	// Limits and validation.
	many := make([]string, 101)
	for i := range many {
		many[i] = uuid.NewString()
	}
	require.Equal(t, "too_many_conversations", testkit.Code(t, bulk(sup, "k-many", many, `{"type":"resolve"}`), http.StatusUnprocessableEntity))
	require.Equal(t, "validation_failed", testkit.Code(t, bulk(sup, "k-dup", []string{ids[0], ids[0]}, `{"type":"resolve"}`), http.StatusUnprocessableEntity))
	require.Equal(t, "validation_failed", testkit.Code(t, bulk(sup, "k-prio-bad", ids, `{"type":"set_priority"}`), http.StatusUnprocessableEntity))
	require.Equal(t, "unknown_team", testkit.Code(t, bulk(sup, "k-team", ids, `{"type":"set_team","team_id":"`+uuid.NewString()+`"}`), http.StatusUnprocessableEntity))

	// Only successful outcomes are stored, in the company of the operation.
	require.Equal(t, 0, e.Count(`SELECT count(*) FROM bulk_operation_items WHERE tenant_id = $1`, other))
	require.Zero(t, e.Count(`SELECT count(*) FROM bulk_operations WHERE idempotency_key = 'k-broken'`),
		"a request where every conversation failed stores nothing")

	// The daily purge removes operations older than 30 days with their items.
	e.Exec(`UPDATE bulk_operations SET created_at = now() - interval '31 days' WHERE idempotency_key = 'k-resolve'`)
	purger := conversations.New(conversations.Deps{Pool: e.DB.AppPool, Logger: testkit.Discard})
	n, err := purger.PurgeBulk(context.Background())
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
	require.Zero(t, e.Count(`SELECT count(*) FROM bulk_operations WHERE idempotency_key = 'k-resolve'`))
	require.NotZero(t, e.Count(`SELECT count(*) FROM bulk_operations WHERE idempotency_key = 'k-resolve-2'`))
}
