//go:build integration && load

package bootstrap_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/simulator"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// envInt reads a tuning knob of the load test.
func envInt(name string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(name)); err == nil && v > 0 {
		return v
	}
	return def
}

// TestLoad_IngestionBaseline is the load baseline of spec 0016: the simulator posts signed
// webhooks at LOAD_RATE per second for LOAD_SECONDS (every tenth one twice, as providers do)
// and the whole pipeline (receipt, job, contact, conversation, message) must keep up.
//
// SLOs (spec 0016 §5), tunable with LOAD_P95_MS and LOAD_DRAIN_SECONDS:
//   - every delivery answers 200; p95 of the answer below LOAD_P95_MS (default 500 ms);
//   - every message ends up stored (waits up to LOAD_DRAIN_SECONDS, default 60 s + 10 s per second of load);
//   - the pipeline sustains at least LOAD_MIN_RATE messages per second from first request to last
//     stored message (default 80: the measured baseline of a 4-core runner, see spec 0016 §5);
//   - exactly one message per distinct event and at most one active conversation per contact.
//
// Run: go test -tags=load -run TestLoad_IngestionBaseline -timeout 30m ./internal/bootstrap
// (LOAD_RATE=200 LOAD_SECONDS=600 for the nightly profile).
func TestLoad_IngestionBaseline(t *testing.T) {
	rate, seconds, contacts := envInt("LOAD_RATE", 50), envInt("LOAD_SECONDS", 10), envInt("LOAD_CONTACTS", 200)
	p95Limit := time.Duration(envInt("LOAD_P95_MS", 500)) * time.Millisecond
	drain := time.Duration(envInt("LOAD_DRAIN_SECONDS", 60+10*seconds)) * time.Second
	minRate := envInt("LOAD_MIN_RATE", 80)

	e := testkit.New(t, func(c *config.Config) {
		c.RateLimitIPPerMinute, c.RateLimitWebhookIPPerMinute = 0, 0 // the load comes from one address
	})
	e.WithWorker()
	tenant := e.Company("Acme", nil)
	admin := e.Login(mustUser(e, "admin-load@example.com", tenant, "admin"))
	admin.Activate(tenant)
	path := connectSimulator(t, admin, "sim-load")
	srv := httptest.NewServer(e.Handler)
	defer srv.Close()
	sender := &simulator.Sender{URL: srv.URL + path, Secret: []byte(signingSecret)}

	var latencies []time.Duration
	var failed, sent int
	distinct := 0
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds+120)*time.Second)
	defer cancel()
	for s := range seconds {
		tick := time.Now()
		batch := make([]channels.InboundEvent, 0, rate)
		for i := range rate {
			n := distinct
			distinct++
			batch = append(batch, simulator.Message(fmt.Sprintf("ev-%d", n), fmt.Sprintf("contact-%d", n%contacts),
				fmt.Sprintf("m-%d", n), "load "+strconv.Itoa(n), time.Now().UTC().Truncate(time.Second)))
			_ = i
		}
		// Every tenth event is delivered twice.
		var dup []channels.InboundEvent
		for i := 0; i < len(batch); i += 10 {
			dup = append(dup, batch[i])
		}
		for _, group := range []struct {
			ev   []channels.InboundEvent
			plan simulator.Plan
		}{{batch, simulator.Plan{Parallel: 64}}, {dup, simulator.Plan{Parallel: 8}}} {
			res, err := sender.Send(ctx, group.ev, group.plan)
			require.NoError(t, err, "second %d", s)
			for _, r := range res {
				sent++
				if r.Err != nil || r.Status != http.StatusOK {
					failed++
					continue
				}
				latencies = append(latencies, r.Latency)
			}
		}
		if wait := time.Second - time.Since(tick); wait > 0 {
			time.Sleep(wait)
		}
	}
	sending := time.Since(start)
	require.Zero(t, failed, "every delivery must answer 200 (%d of %d failed)", failed, sent)

	slices.Sort(latencies)
	p95 := latencies[len(latencies)*95/100]
	p99 := latencies[len(latencies)*99/100]

	drainStart := time.Now()
	require.Eventually(t, func() bool {
		return e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1`, tenant) >= distinct
	}, drain, 200*time.Millisecond, "every message stored within the drain window")
	drained := time.Since(drainStart)

	t.Logf("load: %d events (%d deliveries) in %s · answer p95=%s p99=%s · drained in %s",
		distinct, sent, sending.Round(time.Millisecond), p95, p99, drained.Round(time.Millisecond))
	require.LessOrEqual(t, p95, p95Limit, "p95 of the webhook answer")
	throughput := float64(distinct) / (sending + drained).Seconds()
	t.Logf("load: sustained %.0f msg/s end to end", throughput)
	require.GreaterOrEqual(t, throughput, float64(minRate), "messages per second from first request to last stored message")
	require.Equal(t, distinct, e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1`, tenant), "one message per distinct event")
	require.LessOrEqual(t, e.Count(`SELECT count(*) FROM conversations WHERE tenant_id = $1 AND status <> 'resolved'`, tenant), contacts,
		"one active conversation per contact")
}
