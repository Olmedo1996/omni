//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/catalog/adapters/payments/paymentstest"
	"github.com/Olmedo1996/omni/internal/modules/channels/telegram/telegramtest"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type providerBody struct {
	Provider   string  `json:"provider"`
	Connected  bool    `json:"connected"`
	Enabled    bool    `json:"enabled"`
	TestMode   bool    `json:"test_mode"`
	Hint       *string `json:"hint"`
	WebhookURL *string `json:"webhook_url"`
	Version    int     `json:"version"`
}

type payOrderBody struct {
	ID         string  `json:"id"`
	Status     string  `json:"status"`
	TotalMinor int64   `json:"total_minor"`
	PaidBy     *string `json:"paid_by"`
	MessageID  *string `json:"message_id"`
	Version    int     `json:"version"`
	Payment    struct {
		Method string  `json:"method"`
		URL    *string `json:"url"`
	} `json:"payment"`
}

type payEnv struct {
	*tgEnv
	fake *paymentstest.Fake
}

// newPayments is newTelegram with a fake Mercado Pago and Stripe, and omni served at the
// address its notices name (PUBLIC_BASE_URL), so the fake's notices reach it.
func newPayments(t *testing.T) *payEnv {
	t.Helper()
	tg := telegramtest.New(tgBot)
	tgSrv := httptest.NewServer(tg)
	t.Cleanup(tgSrv.Close)
	fake := paymentstest.New(paymentstest.Options{})
	paySrv := httptest.NewServer(fake)
	t.Cleanup(paySrv.Close)
	omni := httptest.NewUnstartedServer(nil)
	base, err := url.Parse("http://" + omni.Listener.Addr().String())
	require.NoError(t, err)
	e := testkit.New(t, func(c *config.Config) {
		c.Telegram = config.Telegram{Enabled: true, APIBaseURL: tgSrv.URL}
		c.PublicBaseURL = base
		c.Payments = config.Payments{MercadoPagoBaseURL: paySrv.URL, StripeBaseURL: paySrv.URL, BancardBaseURL: paySrv.URL,
			PagoparBaseURL: paySrv.URL, DlocalGoBaseURL: paySrv.URL}
	})
	e.WithWorker()
	omni.Config.Handler = e.Handler
	omni.Start()
	t.Cleanup(omni.Close)
	tenant := e.Company("Acme", nil)
	admin := e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	admin.Activate(tenant)
	w := &tgEnv{t: t, e: e, tg: tg, admin: admin, tenant: tenant, omni: omni}
	body, err := json.Marshal(map[string]any{"provider": "telegram", "name": "Telegram", "config": map[string]string{},
		"credentials": map[string]string{"bot_token": tgBot.Token}})
	require.NoError(t, err)
	w.inbox = testkit.Decode[tgInbox](t, admin.Do(http.MethodPost, "/api/v1/inboxes", string(body)), http.StatusCreated)
	return &payEnv{tgEnv: w, fake: fake}
}

func (w *payEnv) providers() map[string]providerBody {
	w.t.Helper()
	list := testkit.Decode[struct {
		Items []providerBody `json:"items"`
	}](w.t, w.admin.Do(http.MethodGet, "/api/v1/catalog/payment-providers", ""), http.StatusOK)
	out := map[string]providerBody{}
	for _, p := range list.Items {
		out[p.Provider] = p
	}
	return out
}

func (w *payEnv) order(conv, method string, amount int64) payOrderBody {
	w.t.Helper()
	return testkit.Decode[payOrderBody](w.t, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/orders", fmt.Sprintf(
		`{"lines":[{"kind":"shipping","label":"Envío","amount_minor":%d}],"payment":{"method":%q}}`, amount, method)), http.StatusCreated)
}

func (w *payEnv) sendOrder(o payOrderBody, text string) payOrderBody {
	w.t.Helper()
	return testkit.Decode[payOrderBody](w.t, w.admin.Do(http.MethodPost, "/api/v1/orders/"+o.ID+"/send",
		fmt.Sprintf(`{"text":%q,"version":%d}`, text, o.Version)), http.StatusOK)
}

func (w *payEnv) get(id string) payOrderBody {
	w.t.Helper()
	return testkit.Decode[payOrderBody](w.t, w.admin.Do(http.MethodGet, "/api/v1/orders/"+id, ""), http.StatusOK)
}

// post sends a notice as a provider would and returns omni's status.
func (w *payEnv) post(req *http.Request) int {
	w.t.Helper()
	res, err := w.omni.Client().Do(req)
	require.NoError(w.t, err)
	defer func() { _ = res.Body.Close() }()
	_, _ = io.Copy(io.Discard, res.Body)
	return res.StatusCode
}

// linkID is the provider's id of the link of an order, from the fake.
func (w *payEnv) linkID(u string) string {
	w.t.Helper()
	i := strings.LastIndex(u, "/pay/")
	require.Positive(w.t, i, u)
	return u[i+len("/pay/"):]
}

func (w *payEnv) events(outcome, reason string) int {
	q := `SELECT count(*) FROM payment_events WHERE tenant_id = $1 AND outcome = $2 AND coalesce(reason, '') = $3`
	return w.e.Count(q, w.tenant, outcome, reason)
}

// Spec 0067 part 2 through the whole stack: an admin connects Mercado Pago and Stripe with
// keys the provider accepts, an order paid through one gets its link when it is sent, and the
// provider's signed notice marks it paid by the system, once. A notice that is not signed, for
// a link the order no longer has or for another amount changes nothing.
func TestPayments_MercadoPagoAndStripe(t *testing.T) {
	w := newPayments(t)
	agent := w.e.Login(mustUser(w.e, "agent-pay@example.com", w.tenant, "agent"))
	agent.Activate(w.tenant)

	// Connecting: only an admin, with keys the provider accepts.
	require.Equal(t, http.StatusForbidden, agent.Do(http.MethodGet, "/api/v1/catalog/payment-providers", "").Code)
	ps := w.providers()
	require.False(t, ps["mercadopago"].Connected)
	require.False(t, ps["stripe"].Connected)
	require.Equal(t, "provider_rejected", testkit.Code(t, w.admin.Do(http.MethodPut, "/api/v1/catalog/payment-providers/mercadopago",
		`{"enabled":true,"secret":"APP_USR-wrong-token","webhook_secret":"whatever-secret","version":0}`), http.StatusUnprocessableEntity))
	require.Equal(t, http.StatusUnprocessableEntity, w.admin.Do(http.MethodPut, "/api/v1/catalog/payment-providers/mercadopago",
		`{"enabled":true,"secret":"`+paymentstest.MercadoPagoToken+`","version":0}`).Code, "a new provider needs both keys")
	rec := w.admin.Do(http.MethodPut, "/api/v1/catalog/payment-providers/mercadopago", fmt.Sprintf(
		`{"enabled":true,"secret":%q,"webhook_secret":%q,"version":0}`, paymentstest.MercadoPagoToken, paymentstest.MercadoPagoSecret))
	require.NotContains(t, rec.Body.String(), paymentstest.MercadoPagoToken)
	mp := testkit.Decode[providerBody](t, rec, http.StatusOK)
	require.True(t, mp.Connected)
	require.Equal(t, "…0000", *mp.Hint)
	require.True(t, strings.HasPrefix(*mp.WebhookURL, w.omni.URL+"/webhooks/payments/mercadopago/"), *mp.WebhookURL)
	st := testkit.Decode[providerBody](t, w.admin.Do(http.MethodPut, "/api/v1/catalog/payment-providers/stripe", fmt.Sprintf(
		`{"enabled":true,"secret":%q,"webhook_secret":%q,"version":0}`, paymentstest.StripeKey, paymentstest.StripeSecret)), http.StatusOK)
	w.fake.SetStripeWebhook(*st.WebhookURL)
	require.Equal(t, 2, w.e.Count(`SELECT count(*) FROM audit_events WHERE tenant_id = $1 AND action = 'catalog.payment_provider_changed'`, w.tenant))
	require.Zero(t, w.e.Count(`SELECT count(*) FROM audit_events WHERE tenant_id = $1 AND changes::text LIKE '%fake%'`, w.tenant))

	// An order paid through Mercado Pago: the text needs a place for the link.
	ana := telegramtest.From{ID: 4200000501, FirstName: "Ana"}
	require.Equal(t, http.StatusOK, w.deliver(w.tg.Message(ana, "quiero pagar", nil), ""))
	w.settle()
	conv := w.conversation("4200000501")
	o := w.order(conv, "mercadopago", 150050)
	require.Nil(t, o.Payment.URL)
	require.Equal(t, "no_link_placeholder", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/orders/"+o.ID+"/send",
		fmt.Sprintf(`{"text":"Pedido #1","version":%d}`, o.Version)), http.StatusUnprocessableEntity))
	sent := w.sendOrder(o, "Pedido #1\nPagar: {{link}}")
	require.Equal(t, "sent", sent.Status)
	require.NotNil(t, sent.Payment.URL)
	w.waitDelivery(*sent.MessageID, "sent")
	require.Equal(t, "Pedido #1\nPagar: "+*sent.Payment.URL, w.tg.Sent()[len(w.tg.Sent())-1].Text)
	link := w.linkID(*sent.Payment.URL)
	got, ok := w.fake.Get(link)
	require.True(t, ok)
	require.Equal(t, "1500.50", got.Amount)
	require.Equal(t, *mp.WebhookURL, got.NotifyURL)

	// The customer pays: the provider's notice marks the order paid by the system.
	_, err := w.fake.Pay(link)
	require.NoError(t, err)
	paid := w.get(o.ID)
	require.Equal(t, "paid", paid.Status)
	require.Nil(t, paid.PaidBy)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1 AND kind = 'order_paid' AND target_id = $2 AND actor_id IS NULL`, w.tenant, o.ID))
	require.Equal(t, 1, w.events("applied", ""))
	// The same notice again changes nothing; one not signed by the company's secret neither.
	got, _ = w.fake.Get(link)
	again, err := paymentstest.MercadoPagoNotice(*mp.WebhookURL, got.PaymentID, paymentstest.MercadoPagoSecret)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, w.post(again))
	forged, err := paymentstest.MercadoPagoNotice(*mp.WebhookURL, got.PaymentID, "not-the-secret")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, w.post(forged))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM payment_events WHERE tenant_id = $1`, w.tenant))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE tenant_id = $1 AND kind = 'order_paid'`, w.tenant))
	unknown, err := paymentstest.MercadoPagoNotice(w.omni.URL+"/webhooks/payments/mercadopago/"+strings.Repeat("A", 64), got.PaymentID, paymentstest.MercadoPagoSecret)
	require.NoError(t, err)
	require.Equal(t, http.StatusNotFound, w.post(unknown))

	// Stripe: a change after sending expires the old link; a notice for it changes nothing.
	s := w.order(conv, "stripe", 20000)
	s1 := w.sendOrder(s, "Pagá acá: {{link}}")
	old := w.linkID(*s1.Payment.URL)
	changed := testkit.Decode[payOrderBody](t, w.admin.Do(http.MethodPatch, "/api/v1/orders/"+s.ID, fmt.Sprintf(
		`{"lines":[{"kind":"shipping","label":"Envío","amount_minor":25000}],"payment":{"method":"stripe"},"version":%d}`, s1.Version)), http.StatusOK)
	require.Equal(t, "draft", changed.Status)
	require.Nil(t, changed.Payment.URL)
	oldLink, _ := w.fake.Get(old)
	require.True(t, oldLink.Expired)
	stale, err := paymentstest.StripeNotice(*st.WebhookURL, oldLink, true, paymentstest.StripeSecret)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, w.post(stale))
	require.Equal(t, 1, w.events("ignored", "stale_link"))
	s2 := w.sendOrder(changed, "Pagá acá: {{link}}")
	fresh := w.linkID(*s2.Payment.URL)
	require.NotEqual(t, old, fresh)

	// A notice for another amount is recorded and leaves the order sent.
	freshLink, _ := w.fake.Get(fresh)
	less := freshLink
	less.Amount = "100"
	less.ID = "cs_test_other_amount"
	cheap, err := paymentstest.StripeNotice(*st.WebhookURL, less, true, paymentstest.StripeSecret)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, w.post(cheap))
	require.Equal(t, 1, w.events("ignored", "amount_mismatch"))
	require.Equal(t, "sent", w.get(s.ID).Status)
	// A session not paid yet is not recorded, so its later notice still counts.
	unpaid, err := paymentstest.StripeNotice(*st.WebhookURL, freshLink, false, paymentstest.StripeSecret)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, w.post(unpaid))
	require.Equal(t, "sent", w.get(s.ID).Status)
	_, err = w.fake.Pay(fresh)
	require.NoError(t, err)
	require.Equal(t, "paid", w.get(s.ID).Status)
	require.Equal(t, 2, w.events("applied", ""))

	// A provider turned off: its method is refused for new orders.
	ps = w.providers()
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/catalog/payment-providers/stripe",
		fmt.Sprintf(`{"enabled":false,"version":%d}`, ps["stripe"].Version)).Code)
	require.Equal(t, "provider_not_connected", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/orders",
		`{"lines":[{"kind":"shipping","label":"x","amount_minor":100}],"payment":{"method":"stripe"}}`), http.StatusUnprocessableEntity))
}

// Two tabs that send the same order through a provider at once get one link and one message.
func TestPayments_SendTwiceAtOnce(t *testing.T) {
	w := newPayments(t)
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/catalog/payment-providers/mercadopago", fmt.Sprintf(
		`{"enabled":true,"secret":%q,"webhook_secret":%q,"version":0}`, paymentstest.MercadoPagoToken, paymentstest.MercadoPagoSecret)).Code)
	require.Equal(t, http.StatusOK, w.deliver(w.tg.Message(telegramtest.From{ID: 4200000502, FirstName: "Bea"}, "hola", nil), ""))
	w.settle()
	o := w.order(w.conversation("4200000502"), "mercadopago", 9900)
	before := len(w.tg.Sent())
	body := fmt.Sprintf(`{"text":"Pagar: {{link}}","version":%d}`, o.Version)
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Go(func() { codes[i] = w.admin.Do(http.MethodPost, "/api/v1/orders/"+o.ID+"/send", body).Code })
	}
	wg.Wait()
	require.Equal(t, []int{http.StatusOK, http.StatusOK}, codes)
	require.Equal(t, 1, w.fake.Creates())
	waitFor(t, "the message delivered", func() bool { return len(w.tg.Sent()) >= before+1 })
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM messages WHERE tenant_id = $1 AND body LIKE 'Pagar: http%'`, w.tenant))
}
