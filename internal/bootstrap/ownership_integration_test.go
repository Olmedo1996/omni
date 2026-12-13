//go:build integration

package bootstrap_test

import (
	"context"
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

type ownedBody struct {
	ID       string  `json:"id"`
	Assignee *string `json:"assignee_id"`
	Status   string  `json:"status"`
	Version  int     `json:"version"`
}

// Spec 0014 end to end: "Tomar" is atomic, only members own conversations, transfers keep a
// trace and respect who may do them, assignee_only is enforced and nobody answers blind.
func TestOwnership_ClaimAssignAndReplyPolicy(t *testing.T) {
	e := testkit.New(t)
	e.WithWorker()
	tenant, other := e.Company("Acme", nil), e.Company("Beta", nil)
	admin := e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	supervisor := e.Login(mustUser(e, "sup@example.com", tenant, "supervisor"))
	ana := e.Login(mustUser(e, "ana@example.com", tenant, "agent"))
	ben := e.Login(mustUser(e, "ben@example.com", tenant, "agent"))
	cris := e.Login(mustUser(e, "cris@example.com", tenant, "agent")) // in no inbox
	outsider := e.Login(mustUser(e, "out@example.com", other, "admin"))
	for _, c := range []*testkit.Client{admin, supervisor, ana, ben, cris} {
		c.Activate(tenant)
	}
	outsider.Activate(other)
	path := connectSimulator(t, admin, "sim-own")
	srv := httptest.NewServer(e.Handler)
	defer srv.Close()
	sender := &simulator.Sender{URL: srv.URL + path, Secret: []byte(signingSecret)}
	ctx := context.Background()
	_, err := sender.Send(ctx, []channels.InboundEvent{simulator.Message("ev-1", "ana", "pm-1", "hola", time.Now().UTC())}, simulator.Plan{})
	require.NoError(t, err)
	waitFor(t, "conversation", func() bool { return e.Count(`SELECT count(*) FROM conversations WHERE tenant_id = $1`, tenant) == 1 })
	conv := testkit.Decode[convList](t, admin.Do(http.MethodGet, "/api/v1/conversations", ""), http.StatusOK).Items[0]
	url := "/api/v1/conversations/" + conv.ID
	require.Equal(t, http.StatusOK, admin.Do(http.MethodPost, "/api/v1/inboxes/"+conv.InboxID+"/members",
		`{"user_ids":["`+ana.UserID.String()+`","`+ben.UserID.String()+`","`+supervisor.UserID.String()+`"]}`).Code)
	get := func(c *testkit.Client) ownedBody {
		return testkit.Decode[ownedBody](t, c.Do(http.MethodGet, url, ""), http.StatusOK)
	}
	do := func(c *testkit.Client, method, path, body, version string) *httptest.ResponseRecorder {
		if version != "" {
			c.Extra = map[string]string{"If-Match": `"` + version + `"`}
			defer func() { c.Extra = nil }()
		}
		return c.Do(method, path, body)
	}

	// Outsiders and people of no inbox never see it, so cannot take it.
	for _, c := range []*testkit.Client{cris, outsider} {
		require.Equal(t, "not_found", testkit.Code(t, c.Do(http.MethodPost, url+"/claim", ""), http.StatusNotFound))
	}
	// An administrator who was not added to the inbox sees it but cannot own it.
	require.Equal(t, "not_assignable", testkit.Code(t, admin.Do(http.MethodPost, url+"/claim", ""), http.StatusUnprocessableEntity))
	require.Nil(t, get(admin).Assignee)

	// Two people press "Tomar" at the same time, many times: exactly one wins.
	var wg sync.WaitGroup
	codes := make(chan int, 20)
	clientsOf := []*testkit.Client{ana, ben}
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- clientsOf[i%2].Do(http.MethodPost, url+"/claim", "").Code
		}()
	}
	wg.Wait()
	close(codes)
	wins, losses := 0, 0
	for c := range codes {
		switch c {
		case http.StatusOK:
			wins++
		case http.StatusConflict:
			losses++
		default:
			t.Fatalf("unexpected status %d", c)
		}
	}
	require.Equal(t, 1, wins)
	require.Equal(t, 19, losses)
	owned := get(admin)
	require.NotNil(t, owned.Assignee)
	ownerClient, otherClient := ana, ben
	if *owned.Assignee == ben.UserID.String() {
		ownerClient, otherClient = ben, ana
	}
	require.Equal(t, 1, e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'claimed'`, conv.ID))

	// Transfers: a colleague who is neither the owner nor a manager may not; the owner may.
	body := func(id any) string {
		if id == nil {
			return `{"user_id":null}`
		}
		return `{"user_id":"` + id.(string) + `"}`
	}
	require.Equal(t, "forbidden", testkit.Code(t, do(otherClient, http.MethodPut, url+"/assignee", body(otherClient.UserID.String()), itoa(owned.Version)), http.StatusForbidden))
	require.Equal(t, "version_conflict", testkit.Code(t, do(ownerClient, http.MethodPut, url+"/assignee", body(otherClient.UserID.String()), "1"), http.StatusConflict))
	require.Equal(t, "not_assignable", testkit.Code(t, do(ownerClient, http.MethodPut, url+"/assignee", body(cris.UserID.String()), itoa(owned.Version)), http.StatusUnprocessableEntity), "cris is in no inbox")
	moved := testkit.Decode[ownedBody](t, do(ownerClient, http.MethodPut, url+"/assignee", body(otherClient.UserID.String()), itoa(owned.Version)), http.StatusOK)
	require.Equal(t, otherClient.UserID.String(), *moved.Assignee)
	require.Equal(t, 1, e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'transferred' AND target_id = $2`, conv.ID, otherClient.UserID))

	// A supervisor may always reassign, and release it to the queue.
	back := testkit.Decode[ownedBody](t, do(supervisor, http.MethodPut, url+"/assignee", body(nil), itoa(moved.Version)), http.StatusOK)
	require.Nil(t, back.Assignee)
	require.Equal(t, 1, e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'unassigned'`, conv.ID))
	queue := testkit.Decode[convList](t, ana.Do(http.MethodGet, "/api/v1/conversations?assignee=unassigned", ""), http.StatusOK)
	require.Len(t, queue.Items, 1)
	require.Empty(t, testkit.Decode[convList](t, ana.Do(http.MethodGet, "/api/v1/conversations?assignee=me", ""), http.StatusOK).Items)

	// assignee_only: only the owner answers the contact.
	e.Exec(`UPDATE inboxes SET reply_policy = 'assignee_only' WHERE tenant_id = $1`, tenant)
	send := func(c *testkit.Client, id string, extra string) *httptest.ResponseRecorder {
		return c.Do(http.MethodPost, url+"/messages", `{"kind":"message","body":"hola","client_message_id":"`+id+`"`+extra+`}`)
	}
	require.Equal(t, "not_assignee", testkit.Code(t, send(ana, "c-1", ""), http.StatusForbidden), "nobody owns it yet")
	require.Equal(t, http.StatusOK, ana.Do(http.MethodPost, url+"/claim", "").Code)
	require.Equal(t, "not_assignee", testkit.Code(t, send(ben, "c-2", ""), http.StatusForbidden))
	require.Equal(t, http.StatusCreated, ana.Do(http.MethodPost, url+"/messages", `{"kind":"note","body":"nota","client_message_id":"n-1"}`).Code, "notes are not answers")
	require.Equal(t, http.StatusCreated, send(ana, "c-3", "").Code)

	// Nobody answers blind: the contact wrote (seq 1) after what the composer had (0).
	require.Equal(t, "new_messages", testkit.Code(t, send(ana, "c-4", `,"last_seen_seq":0`), http.StatusConflict))
	require.Equal(t, http.StatusCreated, send(ana, "c-4", `,"last_seen_seq":1`).Code)
}

type countsBody struct {
	Mine       int `json:"mine"`
	Unassigned int `json:"unassigned"`
	Open       int `json:"open"`
	Resolved   int `json:"resolved"`
}

// The tabs of the inbox: counts follow ownership and status, only over the inboxes the person
// can see, and never include another company.
func TestConversationCounts(t *testing.T) {
	e := testkit.New(t)
	e.WithWorker()
	tenant, other := e.Company("Acme", nil), e.Company("Beta", nil)
	admin := e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	ana := e.Login(mustUser(e, "ana@example.com", tenant, "agent")) // in no inbox
	outsider := e.Login(mustUser(e, "out@example.com", other, "admin"))
	admin.Activate(tenant)
	ana.Activate(tenant)
	outsider.Activate(other)
	path := connectSimulator(t, admin, "sim-counts")
	otherPath := connectSimulator(t, outsider, "sim-counts-other")
	srv := httptest.NewServer(e.Handler)
	defer srv.Close()
	send := func(p string, contacts ...string) {
		sender := &simulator.Sender{URL: srv.URL + p, Secret: []byte(signingSecret)}
		var evs []channels.InboundEvent
		for i, c := range contacts {
			evs = append(evs, simulator.Message("ev-"+c, c, "pm-"+c, "hola "+strconv.Itoa(i), time.Now().UTC()))
		}
		_, err := sender.Send(context.Background(), evs, simulator.Plan{})
		require.NoError(t, err)
	}
	send(path, "c1", "c2", "c3")
	send(otherPath, "z1", "z2")
	waitFor(t, "conversations", func() bool {
		return e.Count(`SELECT count(*) FROM conversations WHERE tenant_id = $1`, tenant) == 3 &&
			e.Count(`SELECT count(*) FROM conversations WHERE tenant_id = $1`, other) == 2
	})
	counts := func(c *testkit.Client) countsBody {
		return testkit.Decode[countsBody](t, c.Do(http.MethodGet, "/api/v1/conversations/counts", ""), http.StatusOK)
	}
	require.Equal(t, countsBody{Unassigned: 3, Open: 3}, counts(admin))
	require.Equal(t, countsBody{}, counts(ana), "an agent in no inbox sees nothing")

	list := testkit.Decode[convList](t, admin.Do(http.MethodGet, "/api/v1/conversations", ""), http.StatusOK).Items
	require.Equal(t, http.StatusOK, admin.Do(http.MethodPost, "/api/v1/inboxes/"+list[0].InboxID+"/members",
		`{"user_ids":["`+admin.UserID.String()+`"]}`).Code)
	require.Equal(t, http.StatusOK, admin.Do(http.MethodPost, "/api/v1/conversations/"+list[0].ID+"/claim", "").Code)
	admin.Extra = map[string]string{"If-Match": `"` + strconv.Itoa(list[1].Version) + `"`}
	require.Equal(t, http.StatusOK, admin.Do(http.MethodPost, "/api/v1/conversations/"+list[1].ID+"/resolve", "").Code)
	admin.Extra = nil
	require.Equal(t, countsBody{Mine: 1, Unassigned: 1, Open: 2, Resolved: 1}, counts(admin))
	require.Equal(t, countsBody{Unassigned: 2, Open: 2}, counts(outsider), "only its own company")
}
