//go:build integration

package bootstrap_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/catalog/adapters/payments"
	"github.com/Olmedo1996/omni/internal/modules/catalog/adapters/payments/paymentstest"
	"github.com/Olmedo1996/omni/internal/modules/channels/telegram/telegramtest"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// postBody sends a notice as a provider would and returns omni's status and answer.
func (w *payEnv) postBody(req *http.Request) (int, string) {
	w.t.Helper()
	res, err := w.omni.Client().Do(req)
	require.NoError(w.t, err)
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

// guaranies sets the company's currency to PYG and opens a conversation with a customer.
func (w *payEnv) guaranies(tgID int64, name string) string {
	w.t.Helper()
	require.Equal(w.t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/catalog/settings", `{"currency":"PYG","version":0}`).Code)
	require.Equal(w.t, http.StatusOK, w.deliver(w.tg.Message(telegramtest.From{ID: tgID, FirstName: name}, "hola", nil), ""))
	w.settle()
	return w.conversation(fmt.Sprint(tgID))
}

func (w *payEnv) connect(provider, secret, public string, test bool) providerBody {
	w.t.Helper()
	return testkit.Decode[providerBody](w.t, w.admin.Do(http.MethodPut, "/api/v1/catalog/payment-providers/"+provider, fmt.Sprintf(
		`{"enabled":true,"test_mode":%t,"secret":%q,"webhook_secret":%q,"version":0}`, test, secret, public)), http.StatusOK)
}

// Spec 0068 through the whole stack with Bancard: the keys are tried before saving, an order
// in guaraníes gets a page of omni with Bancard's form, and Bancard's confirmation, found by
// its shop_process_id, marks the order paid and gets {"status":"success"} back.
func TestPayments_Bancard(t *testing.T) {
	w := newPayments(t)
	require.Equal(t, "provider_rejected", testkit.Code(t, w.admin.Do(http.MethodPut, "/api/v1/catalog/payment-providers/bancard",
		fmt.Sprintf(`{"enabled":true,"secret":"bancard-wrong-private","webhook_secret":%q,"version":0}`, paymentstest.BancardPublicKey)),
		http.StatusUnprocessableEntity))
	bc := w.connect("bancard", paymentstest.BancardPrivateKey, paymentstest.BancardPublicKey, true)
	require.True(t, bc.TestMode)
	w.fake.SetBancardConfirm(*bc.WebhookURL)
	ps := w.providers()
	require.False(t, ps["mercadopago"].TestMode)

	// A company in pesos cannot charge with Bancard.
	conv := w.guaranies(4200000601, "Carla")
	o := w.order(conv, "bancard", 150000)
	sent := w.sendOrder(o, "Pedido #1\nPagar: {{link}}")
	require.True(t, strings.HasPrefix(*sent.Payment.URL, w.omni.URL+payments.BancardPagePath), *sent.Payment.URL)
	require.True(t, strings.HasSuffix(*sent.Payment.URL, "?test=1"))

	// The page shows Bancard's form of the test environment, with a strict content policy.
	res, err := w.omni.Client().Get(*sent.Payment.URL)
	require.NoError(t, err)
	page, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	require.Equal(t, http.StatusOK, res.StatusCode)
	require.Contains(t, string(page), "/checkout/javascript/dist/bancard-checkout-4.0.0.js")
	require.Contains(t, res.Header.Get("Content-Security-Policy"), "frame-src")
	bad, err := w.omni.Client().Get(w.omni.URL + payments.BancardPagePath + "x%22%3E")
	require.NoError(t, err)
	_ = bad.Body.Close()
	require.Equal(t, http.StatusNotFound, bad.StatusCode)

	process := strings.TrimSuffix(strings.TrimPrefix(*sent.Payment.URL, w.omni.URL+payments.BancardPagePath), "?test=1")
	link, ok := w.fake.ByProcess(process)
	require.True(t, ok)
	require.Equal(t, "150000.00", link.Amount)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM payment_links WHERE tenant_id = $1 AND provider = 'bancard' AND link_id = $2`, w.tenant, link.Ref))

	// A forged confirmation changes nothing; the real one marks the order paid, once.
	link.Paid = true
	forged, err := paymentstest.BancardConfirm(*bc.WebhookURL, link, true, "not-the-private-key")
	require.NoError(t, err)
	code, _ := w.postBody(forged)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, "sent", w.get(o.ID).Status)
	_, err = w.fake.Pay(link.ID)
	require.NoError(t, err)
	paid := w.get(o.ID)
	require.Equal(t, "paid", paid.Status)
	require.Nil(t, paid.PaidBy)
	again, err := paymentstest.BancardConfirm(*bc.WebhookURL, link, true, paymentstest.BancardPrivateKey)
	require.NoError(t, err)
	code, body := w.postBody(again)
	require.Equal(t, http.StatusOK, code)
	require.JSONEq(t, `{"status":"success"}`, body)
	require.Equal(t, 1, w.events("applied", ""))
}

// Pagopar: the customer needs an email; the notice, found by its hash, is checked with
// Pagopar before the order is paid, and Pagopar gets back what it sent.
func TestPayments_Pagopar(t *testing.T) {
	w := newPayments(t)
	pp := w.connect("pagopar", paymentstest.PagoparPrivateKey, paymentstest.PagoparPublicKey, true)
	require.False(t, pp.TestMode, "Pagopar has no test address of its own")
	w.fake.SetPagoparNotify(*pp.WebhookURL)
	conv := w.guaranies(4200000602, "Dario")
	o := w.order(conv, "pagopar", 85000)
	require.Equal(t, "provider_needs_email", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/orders/"+o.ID+"/send",
		fmt.Sprintf(`{"text":"Pagar: {{link}}","version":%d}`, o.Version)), http.StatusUnprocessableEntity))
	_, err := w.e.DB.Pool.Exec(context.Background(), `UPDATE contacts SET email = 'dario@cliente.test'
		WHERE tenant_id = $1 AND id = (SELECT contact_id FROM conversations WHERE id = $2)`, w.tenant, conv)
	require.NoError(t, err)
	sent := w.sendOrder(o, "Pagar: {{link}}")
	i := strings.LastIndex(*sent.Payment.URL, "/pagos/")
	require.Positive(t, i, *sent.Payment.URL)
	hash := (*sent.Payment.URL)[i+len("/pagos/"):]

	// A notice before the payment is answered and changes nothing.
	link, _ := w.fake.Get(hash)
	early, err := paymentstest.PagoparNotice(*pp.WebhookURL, link, paymentstest.PagoparPrivateKey)
	require.NoError(t, err)
	code, body := w.postBody(early)
	require.Equal(t, http.StatusOK, code)
	require.Contains(t, body, hash)
	require.Equal(t, "sent", w.get(o.ID).Status)

	_, err = w.fake.Pay(hash)
	require.NoError(t, err)
	require.Equal(t, "paid", w.get(o.ID).Status)
	link, _ = w.fake.Get(hash)
	forged, err := paymentstest.PagoparNotice(*pp.WebhookURL, link, "not-the-private-key")
	require.NoError(t, err)
	code, _ = w.postBody(forged)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM payment_events WHERE tenant_id = $1`, w.tenant))
}

// dLocal Go: omni believes the payment it reads with the company's keys, not the notice; a
// change after sending leaves a late payment of the old link recorded as stale.
func TestPayments_DlocalGo(t *testing.T) {
	w := newPayments(t)
	dl := w.connect("dlocalgo", paymentstest.DlocalGoSecretKey, paymentstest.DlocalGoAPIKey, true)
	require.True(t, dl.TestMode)
	conv := w.guaranies(4200000603, "Eva")
	o := w.order(conv, "dlocalgo", 99000)
	s1 := w.sendOrder(o, "Pagar: {{link}}")
	old := (*s1.Payment.URL)[strings.LastIndex(*s1.Payment.URL, "/")+1:]
	changed := testkit.Decode[payOrderBody](t, w.admin.Do(http.MethodPatch, "/api/v1/orders/"+o.ID, fmt.Sprintf(
		`{"lines":[{"kind":"shipping","label":"Envío","amount_minor":120000}],"payment":{"method":"dlocalgo"},"version":%d}`, s1.Version)), http.StatusOK)
	_, err := w.fake.Pay(old)
	require.NoError(t, err)
	require.Equal(t, 1, w.events("ignored", "stale_link"))
	require.Equal(t, "draft", w.get(o.ID).Status)

	s2 := w.sendOrder(changed, "Pagar: {{link}}")
	fresh := (*s2.Payment.URL)[strings.LastIndex(*s2.Payment.URL, "/")+1:]
	// A notice of a payment that is not paid yet changes nothing.
	early, err := paymentstest.DlocalGoNotice(*dl.WebhookURL, fresh)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, w.post(early))
	require.Equal(t, "sent", w.get(o.ID).Status)
	_, err = w.fake.Pay(fresh)
	require.NoError(t, err)
	require.Equal(t, "paid", w.get(o.ID).Status)
	require.Equal(t, 1, w.events("applied", ""))

	// The editor's providers: dLocal Go charges in USD nowhere.
	require.Equal(t, http.StatusOK, w.admin.Do(http.MethodPut, "/api/v1/catalog/settings", `{"currency":"USD","version":1}`).Code)
	u := w.order(conv, "dlocalgo", 5000)
	require.Equal(t, "provider_currency", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/orders/"+u.ID+"/send",
		fmt.Sprintf(`{"text":"Pagar: {{link}}","version":%d}`, u.Version)), http.StatusUnprocessableEntity))
}
