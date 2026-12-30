package payments_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/catalog/adapters/payments"
	"github.com/Olmedo1996/omni/internal/modules/catalog/adapters/payments/paymentstest"
	"github.com/Olmedo1996/omni/internal/modules/catalog/app"
	"github.com/Olmedo1996/omni/internal/modules/catalog/domain"
)

func pyCheckout(process int64) domain.Checkout {
	c := checkout()
	c.Currency, c.TotalMinor, c.Process = "PYG", 150000, process
	c.Title = "Pedido #7 de la tienda de prueba"
	c.Lines = []domain.CheckoutLine{{Name: "Remera", Quantity: 2, AmountMinor: 120000}, {Name: "Envío", Quantity: 1, AmountMinor: 30000}}
	c.Buyer = domain.Buyer{Name: "Ana Pérez", Email: "ana@cliente.test", Phone: "+595981000000"}
	return c
}

func TestBancard_LinkAndConfirmation(t *testing.T) {
	fake, g := setup(t)
	ctx := context.Background()
	a := acc(paymentstest.BancardPrivateKey, paymentstest.BancardPublicKey)
	l, err := g.CreateLink(ctx, domain.ProviderBancard, a, pyCheckout(1001))
	require.NoError(t, err)
	require.Equal(t, "1001", l.ID)
	require.True(t, strings.HasPrefix(l.URL, "https://omni.example"+payments.BancardPagePath), l.URL)
	process := strings.TrimPrefix(l.URL, "https://omni.example"+payments.BancardPagePath)
	got, ok := fake.ByProcess(process)
	require.True(t, ok)
	require.Equal(t, "150000.00", got.Amount)
	require.LessOrEqual(t, len([]rune(got.Title)), 20, "Bancard shows at most 20 characters")

	// The same shop_process_id again is refused by Bancard: omni asks a new number per link.
	_, err = g.CreateLink(ctx, domain.ProviderBancard, a, pyCheckout(1001))
	require.ErrorIs(t, err, domain.ErrProviderRejected)
	_, err = g.CreateLink(ctx, domain.ProviderBancard, a, checkout())
	require.ErrorIs(t, err, domain.ErrProviderCurrency)

	test := a
	test.Test = true
	tl, err := g.CreateLink(ctx, domain.ProviderBancard, test, pyCheckout(1002))
	require.NoError(t, err)
	require.True(t, strings.HasSuffix(tl.URL, "?test=1"))

	got.Paid = true
	req, err := paymentstest.BancardConfirm("https://omni.example/hook", got, true, paymentstest.BancardPrivateKey)
	require.NoError(t, err)
	n, ok, ack, err := g.ReadNotice(ctx, domain.ProviderBancard, a, notice(t, req))
	require.NoError(t, err)
	require.True(t, ok)
	require.JSONEq(t, `{"status":"success"}`, string(ack))
	require.Equal(t, domain.Notice{PaymentID: "1001", LinkID: "1001", Paid: true, Currency: "PYG", AmountMinor: 150000}, n)

	rejected, err := paymentstest.BancardConfirm("https://omni.example/hook", got, false, paymentstest.BancardPrivateKey)
	require.NoError(t, err)
	n, _, _, err = g.ReadNotice(ctx, domain.ProviderBancard, a, notice(t, rejected))
	require.NoError(t, err)
	require.False(t, n.Paid)

	forged, err := paymentstest.BancardConfirm("https://omni.example/hook", got, true, "another-private-key")
	require.NoError(t, err)
	_, _, _, err = g.ReadNotice(ctx, domain.ProviderBancard, a, notice(t, forged))
	require.ErrorIs(t, err, app.ErrBadSignature)
	require.NoError(t, g.ExpireLink(ctx, domain.ProviderBancard, a, l.ID), "nothing to expire")
}

func TestBancard_ScriptAddress(t *testing.T) {
	g := payments.New(nil, payments.Bases{})
	require.Equal(t, "https://vpos.infonet.com.py/checkout/javascript/dist/bancard-checkout-4.0.0.js", g.BancardScript(false))
	require.Equal(t, "https://vpos.infonet.com.py:8888", g.BancardOrigin(true))
	require.True(t, payments.ValidBancardProcess("abcDEF123_-"))
	require.False(t, payments.ValidBancardProcess(`x"><script>`))
}

func TestPagopar_LinkAndNotice(t *testing.T) {
	fake, g := setup(t)
	ctx := context.Background()
	a := acc(paymentstest.PagoparPrivateKey, paymentstest.PagoparPublicKey)
	c := pyCheckout(2001)
	l, err := g.CreateLink(ctx, domain.ProviderPagopar, a, c)
	require.NoError(t, err)
	srvBase := strings.TrimSuffix(l.URL, "/pagos/"+l.ID)
	require.True(t, strings.HasPrefix(srvBase, "http://127.0.0.1"), l.URL)

	noEmail := pyCheckout(2002)
	noEmail.Buyer.Email = ""
	_, err = g.CreateLink(ctx, domain.ProviderPagopar, a, noEmail)
	require.ErrorIs(t, err, domain.ErrProviderNeedsEmail)
	_, err = g.CreateLink(ctx, domain.ProviderPagopar, acc("pagopar-other", paymentstest.PagoparPublicKey), pyCheckout(2003))
	require.ErrorIs(t, err, domain.ErrProviderRejected)

	got, _ := fake.Get(l.ID)
	req, err := paymentstest.PagoparNotice("https://omni.example/hook", got, paymentstest.PagoparPrivateKey)
	require.NoError(t, err)
	n, ok, ack, err := g.ReadNotice(ctx, domain.ProviderPagopar, a, notice(t, req))
	require.NoError(t, err)
	require.True(t, ok)
	require.False(t, n.Paid, "the lookup says it is not paid yet")
	require.Contains(t, string(ack), l.ID, "Pagopar gets back what it sent")

	sink := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer sink.Close()
	fake.SetPagoparNotify(sink.URL)
	_, err = fake.Pay(l.ID)
	require.NoError(t, err)
	got, _ = fake.Get(l.ID)
	req, err = paymentstest.PagoparNotice("https://omni.example/hook", got, paymentstest.PagoparPrivateKey)
	require.NoError(t, err)
	n, ok, _, err = g.ReadNotice(ctx, domain.ProviderPagopar, a, notice(t, req))
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, domain.Notice{PaymentID: l.ID, LinkID: l.ID, Paid: true, Currency: "PYG", AmountMinor: 150000}, n)

	forged, err := paymentstest.PagoparNotice("https://omni.example/hook", got, "another-private")
	require.NoError(t, err)
	_, _, _, err = g.ReadNotice(ctx, domain.ProviderPagopar, a, notice(t, forged))
	require.ErrorIs(t, err, app.ErrBadSignature)
}

func TestDlocalGo_LinkAndNotice(t *testing.T) {
	fake, g := setup(t)
	ctx := context.Background()
	a := acc(paymentstest.DlocalGoSecretKey, paymentstest.DlocalGoAPIKey)
	sink := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer sink.Close()
	c := pyCheckout(0)
	c.NotifyURL = sink.URL
	l, err := g.CreateLink(ctx, domain.ProviderDlocalGo, a, c)
	require.NoError(t, err)
	got, _ := fake.Get(l.ID)
	require.Equal(t, "150000", got.Amount)
	require.Equal(t, c.IdempotencyKey, got.Ref)
	usd := checkout()
	usd.Currency = "USD"
	_, err = g.CreateLink(ctx, domain.ProviderDlocalGo, a, usd)
	require.ErrorIs(t, err, domain.ErrProviderCurrency)

	req, err := paymentstest.DlocalGoNotice("https://omni.example/hook", l.ID)
	require.NoError(t, err)
	n, ok, _, err := g.ReadNotice(ctx, domain.ProviderDlocalGo, a, notice(t, req))
	require.NoError(t, err)
	require.True(t, ok)
	require.False(t, n.Paid)

	_, err = fake.Pay(l.ID)
	require.NoError(t, err)
	req, err = paymentstest.DlocalGoNotice("https://omni.example/hook", l.ID)
	require.NoError(t, err)
	n, ok, _, err = g.ReadNotice(ctx, domain.ProviderDlocalGo, a, notice(t, req))
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, domain.Notice{PaymentID: l.ID, LinkID: l.ID, OrderID: c.OrderID, Ref: c.IdempotencyKey, Paid: true,
		Currency: "PYG", AmountMinor: 150000}, n)

	// A notice of a payment that is not of this account changes nothing.
	req, err = paymentstest.DlocalGoNotice("https://omni.example/hook", "DP-"+uuid.NewString())
	require.NoError(t, err)
	_, ok, _, err = g.ReadNotice(ctx, domain.ProviderDlocalGo, a, notice(t, req))
	require.NoError(t, err)
	require.False(t, ok)
	_, ok, _, err = g.ReadNotice(ctx, domain.ProviderDlocalGo, acc("dlocalgo-other", paymentstest.DlocalGoAPIKey), notice(t, req))
	require.NoError(t, err)
	require.False(t, ok)
}
