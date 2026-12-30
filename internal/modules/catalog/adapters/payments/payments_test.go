package payments_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/catalog/adapters/payments"
	"github.com/Olmedo1996/omni/internal/modules/catalog/adapters/payments/paymentstest"
	"github.com/Olmedo1996/omni/internal/modules/catalog/app"
	"github.com/Olmedo1996/omni/internal/modules/catalog/domain"
)

// notice turns a request into what omni receives.
func notice(t *testing.T, r *http.Request) app.NoticeRequest {
	t.Helper()
	b, err := io.ReadAll(r.Body)
	require.NoError(t, err)
	return app.NoticeRequest{Header: r.Header, Query: r.URL.Query(), Body: b}
}

func setup(t *testing.T) (*paymentstest.Fake, *payments.Gateway) {
	fake := paymentstest.New(paymentstest.Options{})
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	return fake, payments.New(srv.Client(), payments.Bases{MercadoPago: srv.URL, Stripe: srv.URL, Bancard: srv.URL,
		Pagopar: srv.URL, DlocalGo: srv.URL, Public: "https://omni.example"})
}

func acc(secret, public string) app.Account {
	return app.Account{Keys: app.Keys{Secret: secret, WebhookSecret: public}}
}

func checkout() domain.Checkout {
	id := uuid.New()
	return domain.Checkout{OrderID: id, Number: 7, Title: "Pedido #7", Currency: "ARS", TotalMinor: 150050,
		NotifyURL: "https://omni.example/webhooks/payments/mercadopago/tok", ReturnURL: "https://omni.example/webhooks/payments/done",
		IdempotencyKey: domain.PaymentRef(id, 2)}
}

func TestCheck(t *testing.T) {
	_, g := setup(t)
	ctx := context.Background()
	require.NoError(t, g.Check(ctx, domain.ProviderMercadoPago, acc(paymentstest.MercadoPagoToken, "")))
	require.NoError(t, g.Check(ctx, domain.ProviderStripe, acc(paymentstest.StripeKey, "")))
	require.ErrorIs(t, g.Check(ctx, domain.ProviderStripe, acc("sk_test_wrong", "")), domain.ErrProviderRejected)
	require.ErrorIs(t, g.Check(ctx, domain.ProviderMercadoPago, acc("APP_USR-wrong", "")), domain.ErrProviderRejected)
	require.NoError(t, g.Check(ctx, domain.ProviderBancard, acc(paymentstest.BancardPrivateKey, paymentstest.BancardPublicKey)))
	require.ErrorIs(t, g.Check(ctx, domain.ProviderBancard, acc("bancard-other-private", paymentstest.BancardPublicKey)), domain.ErrProviderRejected)
	require.ErrorIs(t, g.Check(ctx, domain.ProviderBancard, acc(paymentstest.BancardPrivateKey, "bancard-other-public")), domain.ErrProviderRejected)
	require.NoError(t, g.Check(ctx, domain.ProviderPagopar, acc(paymentstest.PagoparPrivateKey, paymentstest.PagoparPublicKey)))
	require.ErrorIs(t, g.Check(ctx, domain.ProviderPagopar, acc("pagopar-other-private", paymentstest.PagoparPublicKey)), domain.ErrProviderRejected)
	require.NoError(t, g.Check(ctx, domain.ProviderDlocalGo, acc(paymentstest.DlocalGoSecretKey, paymentstest.DlocalGoAPIKey)))
	require.ErrorIs(t, g.Check(ctx, domain.ProviderDlocalGo, acc("dlocalgo-other-secret", paymentstest.DlocalGoAPIKey)), domain.ErrProviderRejected)
}

func TestMercadoPago_LinkAndNotice(t *testing.T) {
	fake, g := setup(t)
	ctx := context.Background()
	sink := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer sink.Close()
	c := checkout()
	c.NotifyURL = sink.URL + "/webhooks/payments/mercadopago/tok"
	mp := acc(paymentstest.MercadoPagoToken, paymentstest.MercadoPagoSecret)
	l, err := g.CreateLink(ctx, domain.ProviderMercadoPago, mp, c)
	require.NoError(t, err)
	again, err := g.CreateLink(ctx, domain.ProviderMercadoPago, mp, c)
	require.NoError(t, err)
	require.Equal(t, l, again, "the same idempotency key gives the same link")
	require.Equal(t, 1, fake.Creates())
	got, _ := fake.Get(l.ID)
	require.Equal(t, "1500.50", got.Amount)
	require.Equal(t, c.NotifyURL, got.NotifyURL)

	_, err = fake.Pay(l.ID)
	require.NoError(t, err)
	got, _ = fake.Get(l.ID)
	req, err := paymentstest.MercadoPagoNotice(c.NotifyURL, got.PaymentID, paymentstest.MercadoPagoSecret)
	require.NoError(t, err)
	n, ok, _, err := g.ReadNotice(ctx, domain.ProviderMercadoPago, mp, notice(t, req))
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, domain.Notice{PaymentID: got.PaymentID, OrderID: c.OrderID, Ref: c.IdempotencyKey, Paid: true,
		Currency: "ARS", AmountMinor: 150050}, n)

	bad, err := paymentstest.MercadoPagoNotice(c.NotifyURL, got.PaymentID, "another-secret")
	require.NoError(t, err)
	_, _, _, err = g.ReadNotice(ctx, domain.ProviderMercadoPago, mp, notice(t, bad))
	require.ErrorIs(t, err, app.ErrBadSignature)

	require.NoError(t, g.ExpireLink(ctx, domain.ProviderMercadoPago, mp, l.ID))
	got, _ = fake.Get(l.ID)
	require.True(t, got.Expired)
}

func TestStripe_LinkAndNotice(t *testing.T) {
	fake, g := setup(t)
	ctx := context.Background()
	c := checkout()
	keys := acc(paymentstest.StripeKey, paymentstest.StripeSecret)
	l, err := g.CreateLink(ctx, domain.ProviderStripe, keys, c)
	require.NoError(t, err)
	got, _ := fake.Get(l.ID)
	require.Equal(t, "150050", got.Amount)
	require.Equal(t, "ars", got.Currency)

	req, err := paymentstest.StripeNotice("https://omni.example/hook", got, true, paymentstest.StripeSecret)
	require.NoError(t, err)
	n, ok, _, err := g.ReadNotice(ctx, domain.ProviderStripe, keys, notice(t, req))
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, domain.Notice{PaymentID: l.ID, OrderID: c.OrderID, Ref: c.IdempotencyKey, Paid: true, Currency: "ars", AmountMinor: 150050}, n)

	unpaid, err := paymentstest.StripeNotice("https://omni.example/hook", got, false, paymentstest.StripeSecret)
	require.NoError(t, err)
	n, ok, _, err = g.ReadNotice(ctx, domain.ProviderStripe, keys, notice(t, unpaid))
	require.NoError(t, err)
	require.True(t, ok)
	require.False(t, n.Paid)

	bad, err := paymentstest.StripeNotice("https://omni.example/hook", got, true, "whsec_other")
	require.NoError(t, err)
	_, _, _, err = g.ReadNotice(ctx, domain.ProviderStripe, keys, notice(t, bad))
	require.ErrorIs(t, err, app.ErrBadSignature)

	// A notice older than five minutes is refused.
	g.Now = func() time.Time { return time.Now().Add(10 * time.Minute) }
	old, err := paymentstest.StripeNotice("https://omni.example/hook", got, true, paymentstest.StripeSecret)
	require.NoError(t, err)
	_, _, _, err = g.ReadNotice(ctx, domain.ProviderStripe, keys, notice(t, old))
	require.ErrorIs(t, err, app.ErrBadSignature)
	g.Now = time.Now

	require.NoError(t, g.ExpireLink(ctx, domain.ProviderStripe, keys, l.ID))
	_, err = fake.Pay(l.ID)
	require.Error(t, err, "an expired link cannot be paid")
}

func TestUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
	defer srv.Close()
	g := payments.New(srv.Client(), payments.Bases{Stripe: srv.URL})
	_, err := g.CreateLink(context.Background(), domain.ProviderStripe, acc("sk", ""), checkout())
	require.True(t, errors.Is(err, domain.ErrProviderUnavailable))
}
