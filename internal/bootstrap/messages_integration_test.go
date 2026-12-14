//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/simulator"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type msgBody struct {
	ID       string `json:"id"`
	Seq      int64  `json:"seq"`
	Dir      string `json:"direction"`
	Kind     string `json:"kind"`
	Body     string `json:"body"`
	Delivery string `json:"delivery_status"`
}

type msgList struct {
	Items   []msgBody `json:"items"`
	HasMore bool      `json:"has_more"`
}

// Spec 0012 end to end: incoming messages are stored once per provider id, agents send with
// an idempotency key, the job delivers through the simulator, and delivery states only move
// forward.
func TestMessaging_EndToEnd(t *testing.T) {
	e := testkit.New(t)
	e.WithWorker()
	tenant, other := e.Company("Acme", nil), e.Company("Beta", nil)
	admin := e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	agent := e.Login(mustUser(e, "agent@example.com", tenant, "agent"))
	outsider := e.Login(mustUser(e, "outsider@example.com", other, "admin"))
	admin.Activate(tenant)
	agent.Activate(tenant)
	outsider.Activate(other)
	path := connectSimulator(t, admin, "sim-msg")
	srv := httptest.NewServer(e.Handler)
	defer srv.Close()
	sender := &simulator.Sender{URL: srv.URL + path, Secret: []byte(signingSecret)}
	now := time.Now().UTC().Truncate(time.Second)
	deliver := func(evs ...channels.InboundEvent) {
		t.Helper()
		_, err := sender.Send(context.Background(), evs, simulator.Plan{Duplicates: 2, Parallel: 4})
		require.NoError(t, err)
		waitFor(t, "receipts processed", func() bool {
			return e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND status = 'pending'`, tenant) == 0
		})
	}

	// Incoming: the same provider message under another event id is stored once.
	deliver(simulator.Message("ev-1", "ana", "pm-1", "hola", now), simulator.Message("ev-1b", "ana", "pm-1", "hola", now))
	conv := testkit.Decode[convList](t, admin.Do(http.MethodGet, "/api/v1/conversations", ""), http.StatusOK).Items
	require.Len(t, conv, 1)
	url := "/api/v1/conversations/" + conv[0].ID
	msgs := testkit.Decode[msgList](t, admin.Do(http.MethodGet, url+"/messages", ""), http.StatusOK)
	require.Len(t, msgs.Items, 1)
	require.Equal(t, msgBody{ID: msgs.Items[0].ID, Seq: 1, Dir: "incoming", Kind: "message", Body: "hola", Delivery: "none"}, msgs.Items[0])
	require.True(t, testkit.Decode[convBody](t, admin.Do(http.MethodGet, url, ""), http.StatusOK).Unread)

	// Visibility: an agent outside the inbox and another company see nothing.
	for _, c := range []*testkit.Client{agent, outsider} {
		require.Equal(t, "not_found", testkit.Code(t, c.Do(http.MethodGet, url+"/messages", ""), http.StatusNotFound))
		require.Equal(t, "not_found", testkit.Code(t, c.Do(http.MethodPost, url+"/messages",
			`{"kind":"note","body":"x","client_message_id":"c-x"}`), http.StatusNotFound))
	}

	// Outgoing: idempotent per client id, then delivered by the job.
	post := `{"kind":"message","body":"buenas","client_message_id":"c-1"}`
	first := testkit.Decode[msgBody](t, admin.Do(http.MethodPost, url+"/messages", post), http.StatusCreated)
	require.Equal(t, int64(2), first.Seq)
	require.Equal(t, "pending", first.Delivery)
	again := testkit.Decode[msgBody](t, admin.Do(http.MethodPost, url+"/messages", post), http.StatusOK)
	require.Equal(t, first.ID, again.ID)
	waitFor(t, "message sent", func() bool {
		return e.Count(`SELECT count(*) FROM messages WHERE id = $1 AND delivery_status = 'sent' AND provider_message_id = $2`,
			first.ID, "sim_"+first.ID) == 1
	})
	require.Equal(t, "invalid_message", testkit.Code(t, admin.Do(http.MethodPost, url+"/messages",
		`{"kind":"message","body":"   ","client_message_id":"c-2"}`), http.StatusUnprocessableEntity))

	// Delivery states only move forward; late and repeated ones change nothing.
	providerID := "sim_" + first.ID
	state := func() string {
		return testkit.Decode[msgList](t, admin.Do(http.MethodGet, url+"/messages", ""), http.StatusOK).Items[0].Delivery
	}
	deliver(simulator.Status("st-1", "ana", providerID, "read", now))
	require.Equal(t, "read", state())
	deliver(simulator.Status("st-2", "ana", providerID, "delivered", now), simulator.Status("st-3", "ana", providerID, "failed", now),
		simulator.Status("st-4", "ana", "pm-unknown", "delivered", now.Add(-11*time.Minute)))
	require.Equal(t, "read", state(), "a late delivered or failed never moves a read message back")
	// Spec 0020 §4: a state of a message never stored as sent is retried for 10 minutes
	// after it happened, then discarded (an old one at once).
	require.Equal(t, 1, e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND provider_event_id = 'st-4'
		AND status = 'discarded' AND outcome = 'unknown_message'`, tenant))

	// A note is stored, never delivered, and works on a resolved conversation; a message does not.
	note := testkit.Decode[msgBody](t, admin.Do(http.MethodPost, url+"/messages",
		`{"kind":"note","body":"cliente VIP","client_message_id":"c-note"}`), http.StatusCreated)
	require.Equal(t, "none", note.Delivery)
	require.Equal(t, 0, e.Count(`SELECT count(*) FROM river_job WHERE kind = 'conversations.deliver_message' AND args->>'message_id' = $1`, note.ID))
	admin.Extra = map[string]string{"If-Match": `"` + itoa(testkit.Decode[convBody](t, admin.Do(http.MethodGet, url, ""), http.StatusOK).Version) + `"`}
	require.Equal(t, http.StatusOK, admin.Do(http.MethodPost, url+"/resolve", "").Code)
	admin.Extra = nil
	require.Equal(t, "conversation_resolved", testkit.Code(t, admin.Do(http.MethodPost, url+"/messages",
		`{"kind":"message","body":"hola?","client_message_id":"c-late"}`), http.StatusConflict))
	require.Equal(t, http.StatusCreated, admin.Do(http.MethodPost, url+"/messages",
		`{"kind":"note","body":"cerrado","client_message_id":"c-note2"}`).Code)

	// Pagination, newest first.
	page := testkit.Decode[msgList](t, admin.Do(http.MethodGet, url+"/messages?limit=2", ""), http.StatusOK)
	require.True(t, page.HasMore)
	require.Equal(t, []int64{4, 3}, []int64{page.Items[0].Seq, page.Items[1].Seq})
	rest := testkit.Decode[msgList](t, admin.Do(http.MethodGet, url+"/messages?limit=2&before_seq=3", ""), http.StatusOK)
	require.False(t, rest.HasMore)
	require.Equal(t, []int64{2, 1}, []int64{rest.Items[0].Seq, rest.Items[1].Seq})
}

// Positions are strictly increasing without gaps or repeats under concurrency, and the
// same client id sent in parallel is stored once.
func TestMessaging_ConcurrentSendsKeepSeqAndIdempotency(t *testing.T) {
	e := testkit.New(t)
	e.WithWorker()
	tenant := e.Company("Acme", nil)
	admin := e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	admin.Activate(tenant)
	path := connectSimulator(t, admin, "sim-conc")
	srv := httptest.NewServer(e.Handler)
	defer srv.Close()
	sender := &simulator.Sender{URL: srv.URL + path, Secret: []byte(signingSecret)}
	_, err := sender.Send(context.Background(), []channels.InboundEvent{simulator.Message("ev-1", "ana", "pm-1", "hola", time.Now().UTC())}, simulator.Plan{})
	require.NoError(t, err)
	waitFor(t, "conversation", func() bool { return e.Count(`SELECT count(*) FROM conversations WHERE tenant_id = $1`, tenant) == 1 })
	conv := testkit.Decode[convList](t, admin.Do(http.MethodGet, "/api/v1/conversations", ""), http.StatusOK).Items[0]
	url := "/api/v1/conversations/" + conv.ID + "/messages"

	const distinct, same = 20, 10
	// One logged-in client per request (a testkit client is not shared between goroutines),
	// created before the race starts.
	ids := make([]string, 0, distinct+same)
	for i := range distinct {
		ids = append(ids, "d-"+itoa(i))
	}
	for range same {
		ids = append(ids, "same")
	}
	clients := make([]*testkit.Client, len(ids))
	for i := range ids {
		clients[i] = e.Login(mustUser(e, "u"+itoa(i)+"@example.com", tenant, "admin"))
		clients[i].Activate(tenant)
	}
	var wg sync.WaitGroup
	codes := make(chan int, len(ids))
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- clients[i].Do(http.MethodPost, url, `{"kind":"note","body":"n","client_message_id":"`+ids[i]+`"}`).Code
		}()
	}
	wg.Wait()
	close(codes)
	for c := range codes {
		require.Contains(t, []int{http.StatusCreated, http.StatusOK}, c)
	}
	require.Equal(t, distinct+1+1, e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1`, tenant), "20 distinct + 1 for 'same' + the incoming one")
	require.Equal(t, distinct+2, e.Count(`SELECT count(DISTINCT seq) FROM messages WHERE tenant_id = $1 AND seq BETWEEN 1 AND $2`, tenant, distinct+2))
	require.Equal(t, distinct+2, e.Count(`SELECT last_seq FROM conversations WHERE id = $1`, conv.ID))
}
