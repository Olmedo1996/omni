//go:build integration

package bootstrap_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/catalog/adapters/payments/paymentstest"
	"github.com/Olmedo1996/omni/internal/modules/channels/telegram/telegramtest"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// Spec 0078 §12: the assignee hears that an order of the conversation was paid, a link past
// its hours expires the order with a line and a webhook and closes the link at the provider,
// and a late payment of that last link still marks it paid.
func TestPayments_PaidNoticeAndExpiry(t *testing.T) {
	w := newPayments(t)
	bob := w.e.Login(mustUser(w.e, "bob-pay@example.com", w.tenant, "agent"))
	bob.Activate(w.tenant)
	testkit.Decode[providerBody](t, w.admin.Do(http.MethodPut, "/api/v1/catalog/payment-providers/mercadopago", fmt.Sprintf(
		`{"enabled":true,"secret":%q,"webhook_secret":%q,"version":0}`, paymentstest.MercadoPagoToken, paymentstest.MercadoPagoSecret)), http.StatusOK)

	// The hours of a link: 72 until saved, 1 to 720.
	type settings struct {
		Currency  string `json:"currency"`
		LinkHours int    `json:"link_hours"`
		Version   int    `json:"version"`
	}
	st := testkit.Decode[settings](t, w.admin.Do(http.MethodGet, "/api/v1/catalog/settings", ""), http.StatusOK)
	assert.Equal(t, 72, st.LinkHours)
	require.Equal(t, http.StatusUnprocessableEntity, w.admin.Do(http.MethodPut, "/api/v1/catalog/settings",
		fmt.Sprintf(`{"currency":"ARS","link_hours":0,"version":%d}`, st.Version)).Code)
	st = testkit.Decode[settings](t, w.admin.Do(http.MethodPut, "/api/v1/catalog/settings",
		fmt.Sprintf(`{"currency":"ARS","link_hours":2,"version":%d}`, st.Version)), http.StatusOK)
	assert.Equal(t, 2, st.LinkHours)
	st = testkit.Decode[settings](t, w.admin.Do(http.MethodPut, "/api/v1/catalog/settings",
		fmt.Sprintf(`{"currency":"ARS","version":%d}`, st.Version)), http.StatusOK)
	assert.Equal(t, 2, st.LinkHours, "left out, it keeps its value")

	ana := telegramtest.From{ID: 4200000777, FirstName: "Ana"}
	require.Equal(t, http.StatusOK, w.deliver(w.tg.Message(ana, "quiero comprar", nil), ""))
	w.settle()
	conv := w.conversation("4200000777")
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPost, "/api/v1/inboxes/"+w.inbox.ID+"/members", `{"user_ids":["`+bob.UserID.String()+`"]}`).Code)
	cur := testkit.Decode[struct {
		Version int `json:"version"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv, ""), http.StatusOK)
	w.admin.Extra = map[string]string{"If-Match": fmt.Sprintf(`"%d"`, cur.Version)}
	asg := w.admin.Do(http.MethodPut, "/api/v1/conversations/"+conv+"/assignee", `{"user_id":"`+bob.UserID.String()+`"}`)
	require.Equal(t, http.StatusOK, asg.Code, asg.Body.String())
	w.admin.Extra = nil

	// Sent through Mercado Pago: it expires two hours later.
	o := w.order(conv, "mercadopago", 90000)
	before := time.Now()
	sent := w.sendOrder(o, "Pagar: {{link}}")
	var expires time.Time
	require.NoError(t, w.e.DB.Pool.QueryRow(context.Background(), `SELECT expires_at FROM orders WHERE id = $1`, o.ID).Scan(&expires))
	assert.WithinDuration(t, before.Add(2*time.Hour), expires, time.Minute)
	assert.Contains(t, w.admin.Do(http.MethodGet, "/api/v1/orders/"+o.ID, "").Body.String(), `"expires_at":"`)

	// Paid by the provider: Bob, the assignee, gets a notice; the admin does not.
	_, err := w.fake.Pay(w.linkID(*sent.Payment.URL))
	require.NoError(t, err)
	require.Equal(t, "paid", w.get(o.ID).Status)
	require.Eventually(t, func() bool {
		for _, n := range notices(t, bob, "") {
			if n.ConversationID == conv && n.Reason == "order_paid" {
				return n.Actor.Type == "system"
			}
		}
		return false
	}, 20*time.Second, 50*time.Millisecond, "Bob hears the payment")
	for _, n := range notices(t, w.admin, "") {
		assert.NotEqual(t, "order_paid", n.Reason, "only the assignee hears it")
	}

	// A second order whose link's time is over: the sweep expires it and closes the link.
	o2 := w.order(conv, "mercadopago", 50000)
	sent2 := w.sendOrder(o2, "Pagar: {{link}}")
	link2 := w.linkID(*sent2.Payment.URL)
	// One that is not due yet stays sent.
	o3 := w.order(conv, "mercadopago", 30000)
	w.sendOrder(o3, "Pagar: {{link}}")
	w.e.Exec(`UPDATE orders SET expires_at = now() - interval '1 minute' WHERE id = $1`, o2.ID)
	w.e.Exec(`INSERT INTO river_job (kind, args, max_attempts) VALUES ('catalog.expire', '{}', 1)`)
	require.Eventually(t, func() bool { return w.get(o2.ID).Status == "expired" }, 20*time.Second, 50*time.Millisecond)
	assert.Equal(t, "sent", w.get(o3.ID).Status)
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1 AND kind = 'order_expired' AND target_id = $2 AND actor_id IS NULL`, w.tenant, o2.ID))
	require.Eventually(t, func() bool {
		l, ok := w.fake.Get(link2)
		return ok && l.Expired
	}, 10*time.Second, 50*time.Millisecond, "the link is closed at the provider")
	// The sweep again changes nothing.
	w.e.Exec(`INSERT INTO river_job (kind, args, max_attempts) VALUES ('catalog.expire', '{}', 1)`)
	require.Eventually(t, func() bool {
		return w.e.Count(`SELECT count(*) FROM river_job WHERE kind = 'catalog.expire' AND state NOT IN ('completed', 'discarded', 'cancelled')`) == 0
	}, 20*time.Second, 50*time.Millisecond)
	assert.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1 AND kind = 'order_expired'`, w.tenant))

	// A payment of that last link, late, still marks the order paid.
	w.fake.Unexpire(link2)
	_, err = w.fake.Pay(link2)
	require.NoError(t, err)
	assert.Equal(t, "paid", w.get(o2.ID).Status)
}
