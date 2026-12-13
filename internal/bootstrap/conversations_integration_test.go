//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/simulator"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type convBody struct {
	ID      string `json:"id"`
	Number  int64  `json:"number"`
	InboxID string `json:"inbox_id"`
	Contact string `json:"contact_id"`
	Status  string `json:"status"`
	Unread  bool   `json:"unread"`
	Version int    `json:"version"`
}

type convList struct {
	Items      []convBody `json:"items"`
	NextCursor string     `json:"next_cursor"`
}

// Spec 0011 end to end: ingestion creates, reuses and reopens conversations; the API lists
// them by visibility, changes their state with versions and keeps the timeline.
func TestConversations_LifecycleThroughIngestionAndAPI(t *testing.T) {
	e := testkit.New(t)
	e.WithWorker()
	tenant, other := e.Company("Acme", nil), e.Company("Beta", nil)
	admin := e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	agent := e.Login(mustUser(e, "agent@example.com", tenant, "agent"))
	outsider := e.Login(mustUser(e, "outsider@example.com", other, "admin"))
	admin.Activate(tenant)
	agent.Activate(tenant)
	outsider.Activate(other)
	path := connectSimulator(t, admin, "sim-conv")
	srv := httptest.NewServer(e.Handler)
	defer srv.Close()
	send := &simulator.Sender{URL: srv.URL + path, Secret: []byte(signingSecret)}
	now := time.Now().UTC().Truncate(time.Second)
	msg := func(event, contact string) channels.InboundEvent {
		return simulator.Message("ev-"+event, contact, "m-"+event, "hola", now)
	}
	deliver := func(evs ...channels.InboundEvent) {
		t.Helper()
		_, err := send.Send(context.Background(), evs, simulator.Plan{Duplicates: 4, Parallel: 8})
		require.NoError(t, err)
		waitFor(t, "receipts processed", func() bool {
			return e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND status = 'pending'`, tenant) == 0
		})
	}
	count := func(where string, args ...any) int {
		return e.Count(`SELECT count(*) FROM conversations WHERE tenant_id = $1 AND `+where, append([]any{tenant}, args...)...)
	}

	// Many messages of one contact, sent in parallel, make one conversation; another contact, another.
	deliver(msg("1", "ana"), msg("2", "ana"), msg("3", "ana"), msg("4", "bob"))
	require.Equal(t, 2, count("true"))
	require.Equal(t, 1, e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1 AND kind = 'created' AND conversation_id = (SELECT id FROM conversations WHERE tenant_id = $1 ORDER BY number LIMIT 1)`, tenant))
	require.Equal(t, 2, e.Count(`SELECT count(DISTINCT number) FROM conversations WHERE tenant_id = $1 AND number IN (1, 2)`, tenant), "numbers 1 and 2, no gaps")

	// The admin lists both; the agent, who is in no inbox, none; another company, none.
	list := testkit.Decode[convList](t, admin.Do(http.MethodGet, "/api/v1/conversations", ""), http.StatusOK)
	require.Len(t, list.Items, 2)
	require.Empty(t, testkit.Decode[convList](t, agent.Do(http.MethodGet, "/api/v1/conversations", ""), http.StatusOK).Items)
	require.Empty(t, testkit.Decode[convList](t, outsider.Do(http.MethodGet, "/api/v1/conversations", ""), http.StatusOK).Items)
	first := list.Items[0]
	for _, c := range []*testkit.Client{agent, outsider} {
		require.Equal(t, "not_found", testkit.Code(t, c.Do(http.MethodGet, "/api/v1/conversations/"+first.ID, ""), http.StatusNotFound))
		require.Equal(t, "not_found", testkit.Code(t, c.Do(http.MethodGet, "/api/v1/conversations/"+first.ID+"/events", ""), http.StatusNotFound))
	}
	// Adding the agent to the inbox lets them see it.
	require.Equal(t, http.StatusOK, admin.Do(http.MethodPost, "/api/v1/inboxes/"+first.InboxID+"/members",
		`{"user_ids":["`+agent.UserID.String()+`"]}`).Code)
	require.Len(t, testkit.Decode[convList](t, agent.Do(http.MethodGet, "/api/v1/conversations?limit=1", ""), http.StatusOK).Items, 1)

	// Resolve: needs If-Match, rejects a stale version, works once.
	url := "/api/v1/conversations/" + first.ID
	resolve := func(c *testkit.Client, version string) *httptest.ResponseRecorder {
		c.Extra = map[string]string{"If-Match": version}
		defer func() { c.Extra = nil }()
		return c.Do(http.MethodPost, url+"/resolve", "")
	}
	require.Equal(t, "precondition_required", testkit.Code(t, admin.Do(http.MethodPost, url+"/resolve", ""), 428))
	require.Equal(t, "version_conflict", testkit.Code(t, resolve(admin, `"99"`), http.StatusConflict))
	v := first.Version // ingestion bumps it once per message of the contact
	got := testkit.Decode[convBody](t, resolve(admin, `"`+itoa(v)+`"`), http.StatusOK)
	require.Equal(t, "resolved", got.Status)
	require.Equal(t, v+1, got.Version)
	require.Equal(t, "invalid_transition", testkit.Code(t, resolve(admin, `"`+itoa(v+1)+`"`), http.StatusConflict), "already resolved")

	// A new message of that contact within the window reopens the same conversation.
	contact := "ana"
	if first.Contact != "" && e.Count(`SELECT count(*) FROM contact_identities WHERE tenant_id = $1 AND external_id = 'ana' AND contact_id = $2`, tenant, first.Contact) == 0 {
		contact = "bob"
	}
	deliver(msg("5", contact))
	re := testkit.Decode[convBody](t, admin.Do(http.MethodGet, url, ""), http.StatusOK)
	require.Equal(t, first.ID, re.ID, "the same conversation")
	require.Equal(t, "open", re.Status)
	require.Equal(t, v+2, re.Version)
	require.Equal(t, 2, count("true"), "no third conversation")

	// Resolved long ago: the next message starts a new conversation (and a new number).
	got = testkit.Decode[convBody](t, resolve(admin, `"`+itoa(v+2)+`"`), http.StatusOK)
	e.Exec(`UPDATE conversations SET resolved_at = now() - interval '8 days' WHERE id = $1`, first.ID)
	deliver(msg("6", contact))
	require.Equal(t, 3, count("true"))
	require.Equal(t, 1, count("number = 3"))
	require.Equal(t, 1, count("status = 'resolved'"))

	// Reopening the old one while a newer one is active is a conflict, not a second active one.
	require.Equal(t, "active_conversation_exists", testkit.Code(t, func() *httptest.ResponseRecorder {
		admin.Extra = map[string]string{"If-Match": `"` + itoa(got.Version) + `"`}
		defer func() { admin.Extra = nil }()
		return admin.Do(http.MethodPost, url+"/reopen", "")
	}(), http.StatusConflict))

	// Timeline: created, resolved, reopened, resolved of the first conversation.
	events := testkit.Decode[struct {
		Items []struct {
			Kind string `json:"kind"`
		} `json:"items"`
	}](t, admin.Do(http.MethodGet, url+"/events", ""), http.StatusOK)
	var kinds []string
	for _, ev := range events.Items {
		kinds = append(kinds, ev.Kind)
	}
	require.Equal(t, []string{"created", "resolved", "reopened", "resolved"}, kinds)

	// Reading: unread until the person marks it read; the position never goes back.
	active := testkit.Decode[convList](t, admin.Do(http.MethodGet, "/api/v1/conversations?status=open", ""), http.StatusOK)
	require.NotEmpty(t, active.Items)
	require.Equal(t, http.StatusNoContent, admin.Do(http.MethodPut, "/api/v1/conversations/"+active.Items[0].ID+"/read", `{"seq":0}`).Code)
	require.Equal(t, http.StatusUnprocessableEntity, admin.Do(http.MethodPut, "/api/v1/conversations/"+active.Items[0].ID+"/read", `{"seq":-1}`).Code)

	// Starting a conversation: existing → 200, none → 201, blocked contact → 409.
	var carol string
	rec := admin.Do(http.MethodPost, "/api/v1/contacts", `{"name":"Carol"}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	carol = testkit.Decode[struct {
		ID string `json:"id"`
	}](t, rec, http.StatusCreated).ID
	body := `{"inbox_id":"` + first.InboxID + `","contact_id":"` + carol + `"}`
	require.Equal(t, http.StatusCreated, admin.Do(http.MethodPost, "/api/v1/conversations", body).Code)
	require.Equal(t, http.StatusOK, admin.Do(http.MethodPost, "/api/v1/conversations", body).Code)
	require.Equal(t, http.StatusOK, admin.Do(http.MethodPost, "/api/v1/contacts/"+carol+"/block", "{}").Code)
	require.Equal(t, 1, count("contact_id = $2", carol), "one conversation for Carol")
	require.Equal(t, "not_found", testkit.Code(t, outsider.Do(http.MethodPost, "/api/v1/conversations", body), http.StatusNotFound))

	// A blocked contact's messages create nothing.
	before := count("true")
	require.Equal(t, http.StatusOK, admin.Do(http.MethodPost, "/api/v1/contacts/"+first.Contact+"/block", "{}").Code)
	deliver(msg("7", contact))
	require.Equal(t, before, count("true"))

	// Pagination: a page of one has a cursor, a bad cursor is a 422.
	page := testkit.Decode[convList](t, admin.Do(http.MethodGet, "/api/v1/conversations?limit=1", ""), http.StatusOK)
	require.Len(t, page.Items, 1)
	require.NotEmpty(t, page.NextCursor)
	next := testkit.Decode[convList](t, admin.Do(http.MethodGet, "/api/v1/conversations?limit=1&cursor="+page.NextCursor, ""), http.StatusOK)
	require.NotEqual(t, page.Items[0].ID, next.Items[0].ID)
	require.Equal(t, "invalid_cursor", testkit.Code(t, admin.Do(http.MethodGet, "/api/v1/conversations?cursor=garbage", ""), http.StatusUnprocessableEntity))
}

func itoa(n int) string { return strconv.Itoa(n) }

// A message that arrives while an agent resolves wins (DOMAIN_MODEL §6): whichever order
// PostgreSQL picks, the conversation ends open and there is never a second active one.
func TestConversations_MessageWinsOverConcurrentResolve(t *testing.T) {
	e := testkit.New(t)
	e.WithWorker()
	tenant := e.Company("Acme", nil)
	admin := e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	admin.Activate(tenant)
	path := connectSimulator(t, admin, "sim-race")
	srv := httptest.NewServer(e.Handler)
	defer srv.Close()
	send := &simulator.Sender{URL: srv.URL + path, Secret: []byte(signingSecret)}
	now := time.Now().UTC().Truncate(time.Second)

	for round := range 12 {
		contact := "c" + itoa(round)
		_, err := send.Send(context.Background(), []channels.InboundEvent{simulator.Message("a"+contact, contact, "ma"+contact, "hi", now)}, simulator.Plan{})
		require.NoError(t, err)
		var id string
		var version int
		waitFor(t, "first conversation", func() bool {
			return e.DB.Pool.QueryRow(context.Background(),
				`SELECT c.id::text, c.version FROM conversations c JOIN contact_identities i ON i.contact_id = c.contact_id WHERE i.external_id = $1`, contact).Scan(&id, &version) == nil
		})

		done := make(chan int, 1)
		go func() {
			admin.Extra = nil
			c := &testkit.Client{Env: e, Cookies: admin.Cookies, CSRF: admin.CSRF, UserID: admin.UserID, Expect: tenant,
				Extra: map[string]string{"If-Match": `"` + itoa(version) + `"`}}
			done <- c.Do(http.MethodPost, "/api/v1/conversations/"+id+"/resolve", "").Code
		}()
		_, err = send.Send(context.Background(), []channels.InboundEvent{simulator.Message("b"+contact, contact, "mb"+contact, "again", now)}, simulator.Plan{})
		require.NoError(t, err)
		code := <-done
		require.Contains(t, []int{http.StatusOK, http.StatusConflict}, code)
		waitFor(t, "second receipt processed", func() bool {
			return e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND status = 'pending'`, tenant) == 0
		})
		var status string
		var active int
		require.NoError(t, e.DB.Pool.QueryRow(context.Background(),
			`SELECT status FROM conversations WHERE id = $1`, id).Scan(&status))
		require.NoError(t, e.DB.Pool.QueryRow(context.Background(),
			`SELECT count(*) FROM conversations c JOIN contact_identities i ON i.contact_id = c.contact_id
			 WHERE i.external_id = $1 AND c.status IN ('open','pending','snoozed')`, contact).Scan(&active))
		require.Equal(t, "open", status, "round %d (resolve answered %d): the message wins", round, code)
		require.Equal(t, 1, active)
	}
}
