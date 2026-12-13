package simulator_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/simulator"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

var secret = []byte("0123456789abcdef0123")

func TestProviderContract(t *testing.T) {
	var _ integrations.Provider = simulator.Provider{}
	p := simulator.New()
	require.Equal(t, "simulator", p.Key())
	require.NoError(t, integrationsValidate(p))

	acct, err := p.Normalize(map[string]string{"account": " Demo-Sim "}, map[string]string{"signing_secret": string(secret)})
	require.NoError(t, err)
	require.Equal(t, "demo-sim", acct.ExternalID)
	require.Equal(t, string(secret), acct.Credentials["signing_secret"])
	require.NoError(t, p.Verify(context.Background(), acct))

	_, err = p.Normalize(map[string]string{"account": "bad id"}, map[string]string{"signing_secret": string(secret)})
	require.Error(t, err)
	_, err = p.Normalize(map[string]string{"account": "ok"}, map[string]string{"signing_secret": "zq9x"})
	var ve *integrations.ValidationError
	require.ErrorAs(t, err, &ve)
	require.Equal(t, "credentials.signing_secret", ve.Fields[0].Field)
	require.NotContains(t, err.Error(), "zq9x", "no secret in errors")
}

func integrationsValidate(p simulator.Provider) error {
	if p.Key() == "" || len(p.Fields()) == 0 {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func TestParse(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	good := simulator.Envelope(simulator.Message("e1", "c1", "m1", "hola", now))
	evs, err := simulator.Parse(good)
	require.NoError(t, err)
	require.Len(t, evs, 1)
	require.Equal(t, "m1", evs[0].MessageID)

	for name, body := range map[string][]byte{
		"not json":      []byte("{"),
		"unknown field": []byte(`{"events":[],"x":1}`),
		"empty":         []byte(`{"events":[]}`),
		"invalid event": []byte(`{"events":[{"event_id":"e"}]}`),
		"trailing":      append(append([]byte{}, good...), []byte(`{}`)...),
	} {
		_, err := simulator.Parse(body)
		require.Error(t, err, name)
	}
	many := make([]channels.InboundEvent, simulator.MaxEvents+1)
	for i := range many {
		many[i] = simulator.Message("e", "c", "m", "", now)
	}
	_, err = simulator.Parse(simulator.Envelope(many...))
	require.Error(t, err, "too many events")
}

// receiver verifies signatures like ingestion will and records what it accepted.
type receiver struct {
	mu       sync.Mutex
	accepted []string
	rejected int
	status   int
}

func (r *receiver) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	err := channels.Verify(secret, req.Header.Get(channels.HeaderSignature), req.Header.Get(channels.HeaderTimestamp), body, time.Now(), 5*time.Minute)
	r.mu.Lock()
	defer r.mu.Unlock()
	if err != nil {
		r.rejected++
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	evs, err := simulator.Parse(body)
	if err != nil {
		r.rejected++
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	for _, e := range evs {
		r.accepted = append(r.accepted, e.EventID)
	}
	if r.status != 0 {
		w.WriteHeader(r.status)
	}
}

func events(n int) []channels.InboundEvent {
	now := time.Now().UTC().Truncate(time.Second)
	out := make([]channels.InboundEvent, n)
	for i := range out {
		id := string(rune('a' + i))
		out[i] = simulator.Message("ev-"+id, "contact-1", "msg-"+id, "hola "+id, now.Add(time.Duration(i)*time.Second))
	}
	return out
}

func newSender(url string) *simulator.Sender {
	return &simulator.Sender{URL: url, Secret: secret}
}

func TestSendSignedInOrder(t *testing.T) {
	r := &receiver{}
	srv := httptest.NewServer(r)
	defer srv.Close()
	res, err := newSender(srv.URL).Send(context.Background(), events(3), simulator.Plan{})
	require.NoError(t, err)
	require.Len(t, res, 3)
	require.Equal(t, []string{"ev-a", "ev-b", "ev-c"}, r.accepted)
	for _, x := range res {
		require.Equal(t, 200, x.Status)
	}
}

func TestDuplicatesAreConcurrentAndCounted(t *testing.T) {
	r := &receiver{}
	srv := httptest.NewServer(r)
	defer srv.Close()
	res, err := newSender(srv.URL).Send(context.Background(), events(2), simulator.Plan{Duplicates: 9, Parallel: 8})
	require.NoError(t, err)
	require.Len(t, res, 20, "each event 10 times")
	sort.Strings(r.accepted)
	require.Len(t, r.accepted, 20)
	require.Equal(t, 10, count(r.accepted, "ev-a"))
}

func count(xs []string, v string) (n int) {
	for _, x := range xs {
		if x == v {
			n++
		}
	}
	return
}

func TestShuffleIsDeterministicPerSeedAndReorders(t *testing.T) {
	order := func(seed int64) []string {
		r := &receiver{}
		srv := httptest.NewServer(r)
		defer srv.Close()
		_, err := newSender(srv.URL).Send(context.Background(), events(8), simulator.Plan{Shuffle: true, Seed: seed})
		require.NoError(t, err)
		return r.accepted
	}
	a, b := order(7), order(7)
	require.Equal(t, a, b, "same seed, same order")
	require.NotEqual(t, []string{"ev-a", "ev-b", "ev-c", "ev-d", "ev-e", "ev-f", "ev-g", "ev-h"}, a, "reordered")
}

func TestFaults(t *testing.T) {
	for name, f := range map[string]simulator.Fault{
		"bad signature": simulator.FaultBadSignature,
		"stale":         simulator.FaultStaleTimestamp,
		"malformed":     simulator.FaultMalformedBody,
	} {
		t.Run(name, func(t *testing.T) {
			r := &receiver{}
			srv := httptest.NewServer(r)
			defer srv.Close()
			res, err := newSender(srv.URL).Send(context.Background(), events(1), simulator.Plan{Fault: f})
			require.NoError(t, err)
			require.Empty(t, r.accepted)
			require.Equal(t, 1, r.rejected)
			require.GreaterOrEqual(t, res[0].Status, 400)
		})
	}
}

func TestReceiverFailureIsReportedNotHidden(t *testing.T) {
	r := &receiver{status: 503}
	srv := httptest.NewServer(r)
	defer srv.Close()
	res, err := newSender(srv.URL).Send(context.Background(), events(1), simulator.Plan{})
	require.NoError(t, err)
	require.Equal(t, 503, res[0].Status)
}

func TestDelayAndCancel(t *testing.T) {
	r := &receiver{}
	srv := httptest.NewServer(r)
	defer srv.Close()
	start := time.Now()
	_, err := newSender(srv.URL).Send(context.Background(), events(3), simulator.Plan{Delay: 30 * time.Millisecond})
	require.NoError(t, err)
	require.GreaterOrEqual(t, time.Since(start), 60*time.Millisecond, "waits between requests")

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err = newSender(srv.URL).Send(ctx, events(3), simulator.Plan{Delay: time.Second})
	require.Error(t, err, "honours the context")
}

func TestTransportErrorIsInResult(t *testing.T) {
	srv := httptest.NewServer(&receiver{})
	url := srv.URL
	srv.Close()
	res, err := newSender(url).Send(context.Background(), events(1), simulator.Plan{})
	require.NoError(t, err)
	require.Error(t, res[0].Err)
}
