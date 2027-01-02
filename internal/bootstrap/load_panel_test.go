//go:build integration && load

package bootstrap_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/simulator"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// panelOps are the reads and writes of an agent working the inbox, as the panel makes them.
var panelOps = []string{"list", "open", "thread", "note", "live", "unread"}

// TestLoad_AgentPanel is the load of the agent panel (spec 0072): LOAD_PANEL_AGENTS agents work
// one company with LOAD_PANEL_CONVERSATIONS conversations for LOAD_PANEL_SECONDS, each one in a
// loop as the panel does: the list, a conversation and its thread, a note every third turn, and
// the reads of the call window and the bell. Meanwhile customers keep writing at
// LOAD_PANEL_RATE messages per second.
//
// SLOs (spec 0072 §5), tunable with LOAD_PANEL_P95_MS:
//   - no request fails (every answer 2xx);
//   - p95 of each operation below LOAD_PANEL_P95_MS (default 400 ms);
//   - every note is stored once.
//
// Run: go test -tags='integration load' -run TestLoad_AgentPanel -timeout 30m ./internal/bootstrap
// (LOAD_PANEL_AGENTS=200 LOAD_PANEL_CONVERSATIONS=5000 LOAD_PANEL_SECONDS=300 for the nightly profile).
func TestLoad_AgentPanel(t *testing.T) {
	agents := envInt("LOAD_PANEL_AGENTS", 20)
	conversations := envInt("LOAD_PANEL_CONVERSATIONS", 300)
	seconds := envInt("LOAD_PANEL_SECONDS", 20)
	rate := envInt("LOAD_PANEL_RATE", 20)
	p95Limit := time.Duration(envInt("LOAD_PANEL_P95_MS", 400)) * time.Millisecond

	e := testkit.New(t, func(c *config.Config) {
		c.RateLimitIPPerMinute, c.RateLimitWebhookIPPerMinute = 0, 0 // the load comes from one address
	})
	e.WithWorker()
	tenant := e.Company("Acme", nil)
	admin := e.Login(mustUser(e, "admin-panel@example.com", tenant, "admin"))
	admin.Activate(tenant)
	path := connectSimulator(t, admin, "sim-panel")
	srv := httptest.NewServer(e.Handler)
	defer srv.Close()
	sender := &simulator.Sender{URL: srv.URL + path, Secret: []byte(signingSecret)}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds+600)*time.Second)
	defer cancel()

	// The company as it is before the shift: one conversation per customer.
	n := 0
	send := func(count int) {
		batch := make([]channels.InboundEvent, 0, count)
		for range count {
			batch = append(batch, simulator.Message(fmt.Sprintf("pe-%d", n), fmt.Sprintf("customer-%d", n%conversations),
				fmt.Sprintf("pm-%d", n), "hola "+strconv.Itoa(n), time.Now().UTC().Truncate(time.Second)))
			n++
		}
		res, err := sender.Send(ctx, batch, simulator.Plan{Parallel: 32})
		require.NoError(t, err)
		for _, r := range res {
			require.NoError(t, r.Err)
			require.Equal(t, http.StatusOK, r.Status)
		}
	}
	for left := conversations; left > 0; left -= 500 {
		send(min(left, 500))
	}
	require.Eventually(t, func() bool {
		return e.Count(`SELECT count(*) FROM conversations WHERE tenant_id = $1`, tenant) >= conversations
	}, time.Duration(60+conversations/20)*time.Second, 200*time.Millisecond, "the conversations before the shift")
	var ids []string
	rows, err := e.DB.Pool.Query(ctx, `SELECT id::text FROM conversations WHERE tenant_id = $1`, tenant)
	require.NoError(t, err)
	for rows.Next() {
		var id string
		require.NoError(t, rows.Scan(&id))
		ids = append(ids, id)
	}
	require.NoError(t, rows.Err())

	// The agents, members of the inbox.
	var inbox string
	require.NoError(t, e.DB.Pool.QueryRow(ctx, `SELECT id::text FROM inboxes WHERE tenant_id = $1`, tenant).Scan(&inbox))
	clients := make([]*testkit.Client, agents)
	userIDs := make([]string, agents)
	for i := range agents {
		c := e.Login(mustUser(e, fmt.Sprintf("agent-%d@example.com", i), tenant, "agent"))
		c.Activate(tenant)
		clients[i], userIDs[i] = c, c.UserID.String()
	}
	// The API takes up to 50 people at a time.
	for from := 0; from < len(userIDs); from += 50 {
		members, _ := json.Marshal(map[string][]string{"user_ids": userIDs[from:min(from+50, len(userIDs))]})
		require.Equal(t, http.StatusOK, admin.Do(http.MethodPost, "/api/v1/inboxes/"+inbox+"/members", string(members)).Code)
	}

	var mu sync.Mutex
	latencies := map[string][]time.Duration{}
	failures := map[string]int{}
	notes := 0
	record := func(op string, took time.Duration, code int) {
		mu.Lock()
		defer mu.Unlock()
		if code < 200 || code > 299 {
			failures[op]++
			return
		}
		latencies[op] = append(latencies[op], took)
	}
	timed := func(op string, c *testkit.Client, method, path, body string) {
		start := time.Now()
		rec := c.Do(method, path, body)
		record(op, time.Since(start), rec.Code)
	}

	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	var wg sync.WaitGroup
	for i, c := range clients {
		wg.Go(func() {
			r := rand.New(rand.NewPCG(uint64(i), 72))
			for turn := 0; time.Now().Before(deadline); turn++ {
				id := ids[r.IntN(len(ids))]
				timed("list", c, http.MethodGet, "/api/v1/conversations?status=open&limit=25", "")
				timed("open", c, http.MethodGet, "/api/v1/conversations/"+id, "")
				timed("thread", c, http.MethodGet, "/api/v1/conversations/"+id+"/messages", "")
				if turn%3 == 0 {
					body := fmt.Sprintf(`{"kind":"note","body":"nota %d-%d","client_message_id":"load-%d-%d"}`, i, turn, i, turn)
					timed("note", c, http.MethodPost, "/api/v1/conversations/"+id+"/messages", body)
					mu.Lock()
					notes++
					mu.Unlock()
				}
				timed("live", c, http.MethodGet, "/api/v1/calls/live", "")
				timed("unread", c, http.MethodGet, "/api/v1/notifications/unread-count", "")
			}
		})
	}
	// Customers keep writing during the shift.
	for time.Now().Before(deadline) {
		tick := time.Now()
		send(rate)
		if wait := time.Second - time.Since(tick); wait > 0 {
			time.Sleep(wait)
		}
	}
	wg.Wait()

	total := 0
	for _, op := range panelOps {
		l := latencies[op]
		total += len(l) + failures[op]
		require.NotEmpty(t, l, "%s never answered", op)
		slices.Sort(l)
		p95, p99 := l[len(l)*95/100], l[len(l)*99/100]
		t.Logf("panel load: %-6s %6d requests · p95=%s p99=%s · failed %d", op, len(l), p95, p99, failures[op])
	}
	t.Logf("panel load: %d agents, %d conversations, %d requests in %ds (%.0f per second)", agents, len(ids), total, seconds,
		float64(total)/float64(seconds))
	for _, op := range panelOps {
		require.Zero(t, failures[op], "every %s must answer 2xx", op)
		l := latencies[op]
		require.LessOrEqual(t, l[len(l)*95/100], p95Limit, "p95 of %s", op)
	}
	require.Equal(t, notes, e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND kind = 'note'`, tenant), "every note stored once")
}
