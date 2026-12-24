//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/webhooks/domain"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// received is one POST the test receiver got.
type received struct {
	Event, Delivery, Signature string
	Body                       string
}

// receiver is a destination that records what it gets and answers with status.
type receiver struct {
	mu     sync.Mutex
	got    []received
	status atomic.Int32
	srv    *httptest.Server
}

func newReceiver(t *testing.T) *receiver {
	r := &receiver{}
	r.status.Store(http.StatusOK)
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		b, _ := io.ReadAll(req.Body)
		r.mu.Lock()
		r.got = append(r.got, received{
			Event: req.Header.Get("X-Omni-Event"), Delivery: req.Header.Get("X-Omni-Delivery"),
			Signature: req.Header.Get("X-Omni-Signature"), Body: string(b),
		})
		r.mu.Unlock()
		w.WriteHeader(int(r.status.Load()))
	}))
	t.Cleanup(r.srv.Close)
	return r
}

func (r *receiver) of(event string) []received {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []received
	for _, g := range r.got {
		if g.Event == event {
			out = append(out, g)
		}
	}
	return out
}

type webhookOut struct {
	ID      string   `json:"id"`
	Status  string   `json:"status"`
	Version int32    `json:"version"`
	Events  []string `json:"events"`
	Rotated *string  `json:"rotated_until"`
}

type webhookSecret struct {
	Webhook webhookOut `json:"webhook"`
	Secret  string     `json:"secret"`
}

type deliveryOut struct {
	ID         string  `json:"id"`
	Event      string  `json:"event"`
	Status     string  `json:"status"`
	Attempts   int32   `json:"attempts"`
	Code       *int32  `json:"last_status_code"`
	Error      *string `json:"last_error"`
	NextAt     *string `json:"next_attempt_at"`
	Body       string  `json:"body"`
	DurationMs *int32  `json:"last_duration_ms"`
}

// runScheduledTries makes the scheduled retries of webhooks due now, instead of in minutes.
func runScheduledTries(e *testkit.Env) {
	e.Exec(`UPDATE river_job SET scheduled_at = now() WHERE kind = 'webhooks.deliver' AND state = 'scheduled'`)
}

// Spec 0043 §12 (part 2): an administrator creates a webhook; an incoming message reaches it
// signed; a failing destination is retried, the webhook pauses after three days of failures and
// an email goes to the administrators; resume, redeliver, rotate and test work.
func TestWebhooks_DeliverRetryPauseAndRedeliver(t *testing.T) {
	w := newAutomationWorld(t, func(c *config.Config) { c.Webhooks.AllowPrivateNetwork = true })
	rcv := newReceiver(t)

	// Only administrators manage webhooks, and the form is checked.
	require.Equal(t, http.StatusForbidden, w.ana.Do(http.MethodGet, "/api/v1/webhooks", "").Code)
	require.Equal(t, "validation_failed", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/webhooks",
		`{"name":"CRM","url":"ftp://example.com","events":["message.created"]}`), http.StatusUnprocessableEntity))

	created := testkit.Decode[webhookSecret](t, w.admin.Do(http.MethodPost, "/api/v1/webhooks",
		`{"name":"CRM","url":"`+rcv.srv.URL+`/hook","events":["message.created","conversation.created","contact.created"]}`), http.StatusCreated)
	require.True(t, strings.HasPrefix(created.Secret, domain.SecretPrefix))
	hook := created.Webhook
	assert.Equal(t, "active", hook.Status)
	list := w.admin.Do(http.MethodGet, "/api/v1/webhooks", "")
	require.Equal(t, http.StatusOK, list.Code)
	assert.NotContains(t, list.Body.String(), created.Secret, "the secret is shown only once")
	require.Equal(t, 0, w.e.Count(`SELECT count(*) FROM webhooks WHERE position(convert_to($1, 'UTF8') in secret_enc) > 0`, created.Secret))

	// A message of a new contact: conversation, contact and message events, each signed.
	w.write("c1", "hola webhook")
	w.wait("the message reached the receiver", func() bool { return len(rcv.of("message.created")) == 1 })
	w.wait("the conversation and contact events too", func() bool {
		return len(rcv.of("conversation.created")) == 1 && len(rcv.of("contact.created")) == 1
	})
	msg := rcv.of("message.created")[0]
	assert.True(t, domain.Verify(msg.Signature, msg.Body, created.Secret, time.Now(), 5*time.Minute), "the signature verifies with the secret")
	var body struct {
		Version  string `json:"version"`
		Event    string `json:"event"`
		ID       string `json:"id"`
		TenantID string `json:"tenant_id"`
		Data     struct {
			Message struct {
				Body      string `json:"body"`
				Direction string `json:"direction"`
			} `json:"message"`
			Conversation struct {
				InboxID string `json:"inbox_id"`
			} `json:"conversation"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(msg.Body), &body))
	assert.Equal(t, "omni.v1", body.Version)
	assert.Equal(t, msg.Delivery, body.ID, "the delivery header names the body")
	assert.Equal(t, w.tenant.String(), body.TenantID)
	assert.Equal(t, "hola webhook", body.Data.Message.Body)
	assert.Equal(t, "incoming", body.Data.Message.Direction)
	assert.Equal(t, w.inbox, body.Data.Conversation.InboxID)

	page := testkit.Decode[struct {
		Items []deliveryOut `json:"items"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/webhooks/"+hook.ID+"/deliveries", ""), http.StatusOK)
	require.Len(t, page.Items, 3)
	for _, d := range page.Items {
		assert.Equal(t, "delivered", d.Status, d.Event)
		require.NotNil(t, d.Code)
		assert.Equal(t, int32(200), *d.Code)
	}

	// The destination fails: the try is recorded with its retry, and failures start counting.
	rcv.status.Store(http.StatusInternalServerError)
	w.write("c1", "segundo")
	var failing deliveryOut
	w.wait("the failed try is recorded", func() bool {
		p := testkit.Decode[struct {
			Items []deliveryOut `json:"items"`
		}](t, w.admin.Do(http.MethodGet, "/api/v1/webhooks/"+hook.ID+"/deliveries?limit=1", ""), http.StatusOK)
		if len(p.Items) == 1 && p.Items[0].Attempts == 1 {
			failing = p.Items[0]
			return true
		}
		return false
	})
	assert.Equal(t, "pending", failing.Status)
	require.NotNil(t, failing.Error)
	assert.Equal(t, "http_status", *failing.Error)
	assert.NotNil(t, failing.NextAt)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM webhooks WHERE id = $1 AND failing_since IS NOT NULL`, hook.ID))

	// Three days of failures later, the next failed try pauses it and emails the admins.
	w.e.Exec(`UPDATE webhooks SET failing_since = now() - interval '4 days' WHERE id = $1`, hook.ID)
	runScheduledTries(w.e)
	w.wait("the webhook is paused", func() bool {
		return w.e.Count(`SELECT count(*) FROM webhooks WHERE id = $1 AND status = 'paused'`, hook.ID) == 1
	})
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM river_job WHERE kind = 'tenancy.send_health_alert' AND args->>'alert' = 'webhook_paused'`))
	// While paused, events find no webhook.
	before := w.e.Count(`SELECT count(*) FROM webhook_deliveries WHERE webhook_id = $1`, hook.ID)
	w.write("c1", "tercero")
	assert.Equal(t, before, w.e.Count(`SELECT count(*) FROM webhook_deliveries WHERE webhook_id = $1`, hook.ID))

	// Resumed, the pending retry goes through and the delivery can be sent again, same id.
	rcv.status.Store(http.StatusOK)
	resumed := testkit.Decode[webhookOut](t, w.admin.Do(http.MethodPost, "/api/v1/webhooks/"+hook.ID+"/resume", ""), http.StatusOK)
	assert.Equal(t, "active", resumed.Status)
	runScheduledTries(w.e)
	w.wait("the retry is delivered", func() bool {
		return w.e.Count(`SELECT count(*) FROM webhook_deliveries WHERE id = $1 AND status = 'delivered' AND attempts = 3`, failing.ID) == 1
	})
	require.Equal(t, "delivery_pending", testkit.Code(t, func() *httptest.ResponseRecorder {
		w.e.Exec(`UPDATE webhook_deliveries SET status = 'pending' WHERE id = $1`, failing.ID)
		defer w.e.Exec(`UPDATE webhook_deliveries SET status = 'delivered' WHERE id = $1`, failing.ID)
		return w.admin.Do(http.MethodPost, "/api/v1/webhooks/"+hook.ID+"/deliveries/"+failing.ID+"/redeliver", "")
	}(), http.StatusConflict))
	again := testkit.Decode[deliveryOut](t, w.admin.Do(http.MethodPost, "/api/v1/webhooks/"+hook.ID+"/deliveries/"+failing.ID+"/redeliver", ""), http.StatusOK)
	assert.Equal(t, "pending", again.Status)
	w.wait("the redelivery arrives with the same id", func() bool {
		n := 0
		for _, g := range rcv.of("message.created") {
			if g.Delivery == failing.ID {
				n++
			}
		}
		return n >= 2
	})

	// A rotation keeps the old secret signing for a day; a stale version is a conflict.
	cur := testkit.Decode[webhookOut](t, w.admin.Do(http.MethodGet, "/api/v1/webhooks/"+hook.ID, ""), http.StatusOK)
	require.Equal(t, "version_conflict", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/webhooks/"+hook.ID+"/rotate-secret",
		`{"version":`+itoa(int(cur.Version)-1)+`}`), http.StatusConflict))
	rotated := testkit.Decode[webhookSecret](t, w.admin.Do(http.MethodPost, "/api/v1/webhooks/"+hook.ID+"/rotate-secret",
		`{"version":`+itoa(int(cur.Version))+`}`), http.StatusOK)
	require.NotEqual(t, created.Secret, rotated.Secret)
	require.NotNil(t, rotated.Webhook.Rotated)

	// A test is sent now, with both signatures, and its answer comes back.
	test := testkit.Decode[deliveryOut](t, w.admin.Do(http.MethodPost, "/api/v1/webhooks/"+hook.ID+"/test", ""), http.StatusOK)
	assert.Equal(t, "webhook.test", test.Event)
	assert.Equal(t, "delivered", test.Status)
	require.NotNil(t, test.DurationMs)
	got := rcv.of("webhook.test")
	require.Len(t, got, 1)
	assert.Equal(t, 2, strings.Count(got[0].Signature, "v1="))
	assert.True(t, domain.Verify(got[0].Signature, got[0].Body, rotated.Secret, time.Now(), 5*time.Minute))
	assert.True(t, domain.Verify(got[0].Signature, got[0].Body, created.Secret, time.Now(), 5*time.Minute))

	// A test of a destination that does not answer is not retried.
	rcv.status.Store(http.StatusServiceUnavailable)
	bad := testkit.Decode[deliveryOut](t, w.admin.Do(http.MethodPost, "/api/v1/webhooks/"+hook.ID+"/test", ""), http.StatusOK)
	assert.Equal(t, "failed", bad.Status)
	assert.Nil(t, bad.NextAt)

	// Only the inboxes chosen: a message of another inbox finds no webhook.
	// An inbox of no one is refused; one that is not this message's (the filter stored, as
	// for an inbox archived later) keeps the message away.
	cur = testkit.Decode[webhookOut](t, w.admin.Do(http.MethodGet, "/api/v1/webhooks/"+hook.ID, ""), http.StatusOK)
	require.Equal(t, "validation_failed", testkit.Code(t, w.admin.Do(http.MethodPut, "/api/v1/webhooks/"+hook.ID, `{"name":"CRM","url":"`+rcv.srv.URL+
		`/hook","events":["message.created"],"inbox_ids":["0193a6a4-0000-7000-8000-000000000099"],"version":`+itoa(int(cur.Version))+`}`), http.StatusUnprocessableEntity))
	w.e.Exec(`UPDATE webhooks SET inbox_ids = ARRAY['0193a6a4-0000-7000-8000-000000000099'::uuid] WHERE id = $1`, hook.ID)
	before = w.e.Count(`SELECT count(*) FROM webhook_deliveries WHERE webhook_id = $1`, hook.ID)
	w.write("c1", "cuarto")
	assert.Equal(t, before, w.e.Count(`SELECT count(*) FROM webhook_deliveries WHERE webhook_id = $1`, hook.ID))

	// Deleting it takes its deliveries.
	require.Equal(t, http.StatusNoContent, w.admin.Do(http.MethodDelete, "/api/v1/webhooks/"+hook.ID, "").Code)
	require.Equal(t, 0, w.e.Count(`SELECT count(*) FROM webhook_deliveries WHERE webhook_id = $1`, hook.ID))
	// No secret and no body in the logs.
	assert.NotContains(t, w.e.Logs.String(), created.Secret)
	assert.NotContains(t, w.e.Logs.String(), "hola webhook")
}
