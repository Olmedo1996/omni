//go:build integration && load

package bootstrap_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/simulator"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// TestLoad_RealtimeFanout measures what ADR-0041 left open: how late LISTEN/NOTIFY delivers an
// event to the sockets while the system ingests LOAD_RATE messages per second. Latency is the
// time from the moment the event was stamped (inside the transaction that changed the data) to
// the moment a socket reads it. SLO: p95 ≤ LOAD_RT_P95_MS (default 1000 ms) and no event lost
// on any socket.
func TestLoad_RealtimeFanout(t *testing.T) {
	rate, seconds := envInt("LOAD_RATE", 100), envInt("LOAD_SECONDS", 10)
	sockets := envInt("LOAD_SOCKETS", 8)
	p95Limit := time.Duration(envInt("LOAD_RT_P95_MS", 1000)) * time.Millisecond

	e := testkit.New(t, func(c *config.Config) { c.RateLimitIPPerMinute, c.RateLimitWebhookIPPerMinute = 0, 0 })
	e.WithWorker()
	tenant := e.Company("Acme", nil)
	admin := e.Login(mustUser(e, "admin-rt@example.com", tenant, "admin"))
	admin.Activate(tenant)
	path := connectSimulator(t, admin, "sim-rt")
	srv := httptest.NewServer(e.Handler)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds+180)*time.Second)
	defer cancel()

	var mu sync.Mutex
	var latencies []time.Duration
	created := make([]int, sockets) // message.created events per socket
	var wg sync.WaitGroup
	for i := range sockets {
		conn, _, err := admin.DialRealtime(ctx, srv, "")
		require.NoError(t, err)
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				_, data, err := conn.Read(ctx)
				if err != nil {
					return
				}
				var ev struct {
					Type string    `json:"type"`
					At   time.Time `json:"at"`
				}
				if json.Unmarshal(data, &ev) != nil || ev.Type != "message.created" {
					continue
				}
				d := time.Since(ev.At)
				mu.Lock()
				latencies = append(latencies, d)
				created[i]++
				mu.Unlock()
			}
		}()
	}

	sender := &simulator.Sender{URL: srv.URL + path, Secret: []byte(signingSecret)}
	total := rate * seconds
	for s := range seconds {
		tick := time.Now()
		batch := make([]channels.InboundEvent, 0, rate)
		for i := range rate {
			n := s*rate + i
			batch = append(batch, simulator.Message(fmt.Sprintf("ev-%d", n), fmt.Sprintf("contact-%d", n%100), fmt.Sprintf("m-%d", n), "rt", time.Now().UTC().Truncate(time.Second)))
		}
		res, err := sender.Send(ctx, batch, simulator.Plan{Parallel: 64})
		require.NoError(t, err)
		for _, r := range res {
			require.NoError(t, r.Err)
		}
		if wait := time.Second - time.Since(tick); wait > 0 {
			time.Sleep(wait)
		}
	}
	require.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		for _, n := range created {
			if n < total {
				return false
			}
		}
		return true
	}, 60*time.Second, 100*time.Millisecond, "every socket receives every message.created")
	cancel()
	wg.Wait()

	mu.Lock()
	defer mu.Unlock()
	slices.Sort(latencies)
	p50, p95, p99 := latencies[len(latencies)/2], latencies[len(latencies)*95/100], latencies[len(latencies)*99/100]
	t.Logf("realtime: %d sockets x %d events · delay p50=%s p95=%s p99=%s", sockets, total, p50, p95, p99)
	require.LessOrEqual(t, p95, p95Limit, "p95 of NOTIFY delivery")
}
