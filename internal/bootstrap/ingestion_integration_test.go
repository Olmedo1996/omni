//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/simulator"
	"github.com/Olmedo1996/omni/tests/testkit"
)

const signingSecret = "signing-secret-for-tests"

// connectSimulator creates a simulator inbox through the API and returns the path of its
// webhook URL.
func connectSimulator(t *testing.T, admin *testkit.Client, account string) string {
	t.Helper()
	rec := admin.Do(http.MethodPost, "/api/v1/inboxes",
		`{"provider":"simulator","name":"`+account+`","config":{"account":"`+account+`"},"credentials":{"signing_secret":"`+signingSecret+`"}}`)
	in := testkit.Decode[inboxBody](t, rec, http.StatusCreated)
	require.NotNil(t, in.Connection.WebhookURL)
	url := *in.Connection.WebhookURL
	i := strings.Index(url, "/webhooks/")
	require.GreaterOrEqual(t, i, 0)
	return url[i:]
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	require.Eventually(t, cond, 20*time.Second, 50*time.Millisecond, what)
}

// Spec 0010 §12 through the whole stack: the simulator sends the same webhook 10 times in
// parallel and there is one receipt, one job and one contact; faults are rejected with the
// right status and store nothing; a blocked contact is discarded; one company's token never
// reaches another's data.
func TestIngestion_SimulatorEndToEnd(t *testing.T) {
	e := testkit.New(t)
	e.WithWorker()
	tenantA, tenantB := e.Company("Acme", nil), e.Company("Beta", nil)
	adminA := e.Login(mustUser(e, "admin-a@example.com", tenantA, "admin"))
	adminB := e.Login(mustUser(e, "admin-b@example.com", tenantB, "admin"))
	adminA.Activate(tenantA)
	adminB.Activate(tenantB)
	pathA := connectSimulator(t, adminA, "sim-a")
	pathB := connectSimulator(t, adminB, "sim-b")

	srv := httptest.NewServer(e.Handler)
	defer srv.Close()
	sender := func(path string) *simulator.Sender {
		return &simulator.Sender{URL: srv.URL + path, Secret: []byte(signingSecret)}
	}
	now := time.Now().UTC().Truncate(time.Second)
	ev := func(id, contact string) channels.InboundEvent {
		return simulator.Message("ev-"+id, contact, "m-"+id, "hola "+id, now)
	}
	receipts := func(tenant any) int {
		return e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1`, tenant)
	}

	// 10 parallel copies of 3 events: 3 receipts, 3 jobs, and every call is a 200.
	res, err := sender(pathA).Send(context.Background(), []channels.InboundEvent{ev("1", "ana"), ev("2", "ana"), ev("3", "bob")},
		simulator.Plan{Duplicates: 9, Parallel: 10, Shuffle: true, Seed: 3})
	require.NoError(t, err)
	require.Len(t, res, 30)
	for _, r := range res {
		require.NoError(t, r.Err)
		require.Equal(t, http.StatusOK, r.Status)
	}
	require.Equal(t, 3, receipts(tenantA))
	require.Equal(t, 3, e.Count(`SELECT count(*) FROM river_job WHERE kind = 'channels.process_receipt'`))

	// The worker processes them: 2 contacts (ana, bob), every receipt accepted.
	waitFor(t, "receipts processed", func() bool {
		return e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND status = 'processed' AND outcome = 'accepted'`, tenantA) == 3
	})
	require.Equal(t, 2, e.Count(`SELECT count(*) FROM contact_identities WHERE tenant_id = $1`, tenantA))
	require.Zero(t, receipts(tenantB), "nothing in the other company")

	// Faults store nothing and answer the right status.
	for fault, want := range map[simulator.Fault]int{
		simulator.FaultBadSignature: http.StatusUnauthorized, simulator.FaultStaleTimestamp: http.StatusUnauthorized,
		simulator.FaultMalformedBody: http.StatusBadRequest, // signed, but not a webhook
	} {
		res, err = sender(pathA).Send(context.Background(), []channels.InboundEvent{ev("fault-"+string(fault), "eve")}, simulator.Plan{Fault: fault})
		require.NoError(t, err)
		require.Equal(t, want, res[0].Status, fault)
	}
	require.Equal(t, 3, receipts(tenantA))

	// A valid signature over a body that is not a webhook is a 400.
	body := []byte(`{"events":[{"event_id":"x"}]}`)
	req := httptest.NewRequest(http.MethodPost, pathA, strings.NewReader(string(body)))
	rec := httptest.NewRecorder()
	fresh := time.Now().UTC()
	req.Header.Set(channels.HeaderTimestamp, fresh.Format(time.RFC3339))
	req.Header.Set(channels.HeaderSignature, channels.Sign([]byte(signingSecret), fresh, body))
	e.Handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	// Unknown things all look alike: 404 with the same body.
	notFound := func(path string) string {
		r := httptest.NewRecorder()
		e.Handler.ServeHTTP(r, httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}")))
		require.Equal(t, http.StatusNotFound, r.Code, path)
		return strings.ReplaceAll(r.Body.String(), path, "")
	}
	wrongProvider := strings.Replace(pathA, "/simulator/", "/dev_fake/", 1)
	forged := pathA[:len(pathA)-4] + "AAAA"
	garbage := "/webhooks/simulator/not-a-token"
	_ = notFound(wrongProvider)
	_ = notFound(forged)
	_ = notFound(garbage)
	// The token of B with the tenant prefix of A: it cannot see A's rows (RLS) and is 404.
	mixed := "/webhooks/simulator/" + strings.Split(pathA, "/")[3][:22] + strings.Split(pathB, "/")[3][22:]
	_ = notFound(mixed)

	// A blocked contact is discarded, not stored as a message of anyone.
	var contactID string
	require.NoError(t, e.DB.Pool.QueryRow(context.Background(),
		`SELECT contact_id::text FROM contact_identities WHERE tenant_id = $1 AND external_id = 'ana'`, tenantA).Scan(&contactID))
	require.Equal(t, http.StatusOK, adminA.Do(http.MethodPost, "/api/v1/contacts/"+contactID+"/block", "").Code)
	_, err = sender(pathA).Send(context.Background(), []channels.InboundEvent{ev("4", "ana")}, simulator.Plan{})
	require.NoError(t, err)
	waitFor(t, "blocked discarded", func() bool {
		return e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND status = 'discarded' AND outcome = 'contact_blocked'`, tenantA) == 1
	})

	// B has its own, separate receipts.
	_, err = sender(pathB).Send(context.Background(), []channels.InboundEvent{ev("1", "ana")}, simulator.Plan{})
	require.NoError(t, err)
	require.Equal(t, 1, receipts(tenantB), "same provider event id in another connection is a different event")
}

// Spec 0013a: finished receipts are purged after 30 days, in every company; pending ones and
// recent ones stay.
func TestReceiptRetention_PurgesOnlyOldFinishedReceipts(t *testing.T) {
	e := testkit.New(t)
	a, b := e.Company("Acme", nil), e.Company("Beta", nil)
	adminA := e.Login(mustUser(e, "a@example.com", a, "admin"))
	adminB := e.Login(mustUser(e, "b@example.com", b, "admin"))
	adminA.Activate(a)
	adminB.Activate(b)
	connectSimulator(t, adminA, "sim-ret-a")
	connectSimulator(t, adminB, "sim-ret-b")
	insert := func(tenant uuid.UUID, ev, status string, age string) {
		processed := "NULL"
		outcome := "NULL"
		if status != "pending" {
			processed = "now() - interval '" + age + "'"
			outcome = "'accepted'"
		}
		e.Exec(`INSERT INTO webhook_receipts (id, tenant_id, connection_id, provider_event_id, kind, event, status, processed_at, outcome)
			SELECT gen_random_uuid(), $1, c.id, $2, 'message', '{"event_id":"x","kind":"message","contact_ref":"c","occurred_at":"2026-12-13T10:00:00Z"}'::jsonb, $3, `+processed+`, `+outcome+`
			FROM channel_connections c WHERE c.tenant_id = $1`, tenant, ev, status)
	}
	for _, tenant := range []uuid.UUID{a, b} {
		insert(tenant, "old-processed", "processed", "31 days")
		insert(tenant, "old-failed", "failed", "40 days")
		insert(tenant, "recent", "processed", "2 days")
		insert(tenant, "old-pending", "pending", "0 seconds")
	}
	m := channels.New(channels.Deps{Pool: e.DB.AppPool})
	n, err := m.PurgeReceipts(context.Background())
	require.NoError(t, err)
	require.EqualValues(t, 4, n)
	for _, tenant := range []uuid.UUID{a, b} {
		require.Equal(t, 2, e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND provider_event_id IN ('recent', 'old-pending')`, tenant))
		require.Equal(t, 0, e.Count(`SELECT count(*) FROM webhook_receipts WHERE tenant_id = $1 AND provider_event_id LIKE 'old-%' AND status <> 'pending'`, tenant))
	}
	n, err = m.PurgeReceipts(context.Background())
	require.NoError(t, err)
	require.Zero(t, n, "idempotent")
}
