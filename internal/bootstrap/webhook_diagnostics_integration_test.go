//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/simulator"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type diagBody struct {
	Health  string `json:"health"`
	Summary struct {
		Pending, Processed, Discarded, Failed int64
		LastReceivedAt                        *string `json:"last_received_at"`
	} `json:"summary"`
	Items []struct {
		ID          string `json:"id"`
		Status      string `json:"status"`
		Outcome     string `json:"outcome"`
		ReplayCount int    `json:"replay_count"`
	} `json:"items"`
	NextCursor string `json:"next_cursor"`
}

// Spec 0017: the diagnostics of an inbox show the health and the receipts without content,
// and a failed receipt is replayed exactly once even when the button is pressed in parallel.
func TestWebhookDiagnostics_HealthAndReplay(t *testing.T) {
	e := testkit.New(t)
	e.WithWorker()
	a, b := e.Company("Acme", nil), e.Company("Beta", nil)
	admin := e.Login(mustUser(e, "admin-a@example.com", a, "admin"))
	agent := e.Login(mustUser(e, "agent-a@example.com", a, "agent"))
	other := e.Login(mustUser(e, "admin-b@example.com", b, "admin"))
	admin.Activate(a)
	agent.Activate(a)
	other.Activate(b)

	rec := admin.Do(http.MethodPost, "/api/v1/inboxes",
		`{"provider":"simulator","name":"diag","config":{"account":"diag"},"credentials":{"signing_secret":"`+signingSecret+`"}}`)
	in := testkit.Decode[inboxBody](t, rec, http.StatusCreated)
	path := (*in.Connection.WebhookURL)[strings.Index(*in.Connection.WebhookURL, "/webhooks/"):]
	base := "/api/v1/inboxes/" + in.ID + "/webhooks"

	// Nothing received yet.
	d := testkit.Decode[diagBody](t, admin.Do(http.MethodGet, base, ""), http.StatusOK)
	require.Equal(t, "waiting", d.Health)
	require.Nil(t, d.Summary.LastReceivedAt)

	srv := httptest.NewServer(e.Handler)
	defer srv.Close()
	now := time.Now().UTC().Truncate(time.Second)
	_, err := (&simulator.Sender{URL: srv.URL + path, Secret: []byte(signingSecret)}).Send(context.Background(),
		[]channels.InboundEvent{
			simulator.Message("ev-1", "ana", "m-1", "texto secreto del contacto", now),
			simulator.Message("ev-2", "ana", "m-2", "otro texto", now),
		}, simulator.Plan{})
	require.NoError(t, err)
	waitFor(t, "receipts processed", func() bool {
		return e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND status = 'processed'`, a) == 2
	})

	rec = admin.Do(http.MethodGet, base, "")
	require.NotContains(t, rec.Body.String(), "texto secreto", "receipts never expose the event")
	d = testkit.Decode[diagBody](t, rec, http.StatusOK)
	require.Equal(t, "healthy", d.Health)
	require.EqualValues(t, 2, d.Summary.Processed)
	require.NotNil(t, d.Summary.LastReceivedAt)
	require.Len(t, d.Items, 2)

	// Paging by cursor, and the filters are validated.
	p1 := testkit.Decode[diagBody](t, admin.Do(http.MethodGet, base+"?limit=1", ""), http.StatusOK)
	require.Len(t, p1.Items, 1)
	require.NotEmpty(t, p1.NextCursor)
	p2 := testkit.Decode[diagBody](t, admin.Do(http.MethodGet, base+"?limit=1&cursor="+p1.NextCursor, ""), http.StatusOK)
	require.Len(t, p2.Items, 1)
	require.NotEqual(t, p1.Items[0].ID, p2.Items[0].ID)
	require.Empty(t, p2.NextCursor)
	require.Equal(t, http.StatusUnprocessableEntity, admin.Do(http.MethodGet, base+"?cursor=nope", "").Code)
	require.Equal(t, http.StatusUnprocessableEntity, admin.Do(http.MethodGet, base+"?status=bogus", "").Code)

	// Only administrators; another company's inbox does not exist.
	require.Equal(t, http.StatusForbidden, agent.Do(http.MethodGet, base, "").Code)
	require.Equal(t, http.StatusNotFound, other.Do(http.MethodGet, base, "").Code)

	// A processed receipt cannot be replayed.
	require.Equal(t, http.StatusConflict, admin.Do(http.MethodPost, base+"/"+d.Items[0].ID+"/replay", "").Code)

	// Break one receipt: the connection is failing; five parallel replays queue it once.
	failed := d.Items[0].ID
	e.Exec(`UPDATE webhook_receipts SET status = 'failed', outcome = 'retries_exhausted' WHERE id = $1`, failed)
	d = testkit.Decode[diagBody](t, admin.Do(http.MethodGet, base+"?status=failed", ""), http.StatusOK)
	require.Equal(t, "failing", d.Health)
	require.Len(t, d.Items, 1)
	require.Equal(t, "retries_exhausted", d.Items[0].Outcome)

	require.Equal(t, http.StatusForbidden, agent.Do(http.MethodPost, base+"/"+failed+"/replay", "").Code)
	require.Equal(t, http.StatusNotFound, other.Do(http.MethodPost, base+"/"+failed+"/replay", "").Code)

	codes := make([]int, 5)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = admin.Do(http.MethodPost, base+"/"+failed+"/replay", "").Code
		}()
	}
	wg.Wait()
	accepted := 0
	for _, c := range codes {
		if c == http.StatusAccepted {
			accepted++
		} else {
			require.Equal(t, http.StatusConflict, c)
		}
	}
	require.Equal(t, 1, accepted, "exactly one replay wins: %v", codes)

	// The worker processes it again without duplicating the message (idempotent).
	waitFor(t, "replayed receipt processed", func() bool {
		return e.Count(`SELECT count(*) FROM webhook_receipts WHERE id = $1 AND status <> 'failed' AND status <> 'pending'`, failed) == 1
	})
	require.Equal(t, 1, e.Count(`SELECT replay_count FROM webhook_receipts WHERE id = $1`, failed))
	require.Equal(t, 2, e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1`, a))
	d = testkit.Decode[diagBody](t, admin.Do(http.MethodGet, base, ""), http.StatusOK)
	require.Equal(t, "healthy", d.Health)
}
