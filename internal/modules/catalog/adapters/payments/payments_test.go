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
	return fake, payments.New(srv.Client(), srv.URL, srv.URL)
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
	require.NoError(t, g.Check(ctx, domain.ProviderMercadoPago, paymentstest.MercadoPagoToken))
	require.NoError(t, g.Check(ctx, domain.ProviderStripe, paymentstest.StripeKey))
	require.ErrorIs(t, g.Check(ctx, domain.ProviderStripe, "sk_test_wrong"), domain.ErrProviderRejected)
	require.ErrorIs(t, g.Check(ctx, domain.ProviderMercadoPago, "APP_USR-wrong"), domain.ErrProviderRejected)
}

func TestMercadoPago_LinkAndNotice(t *testing.T) {
	fake, g := setup(t)
	ctx := context.Background()
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer sink.Close()
	c := checkout()
	c.NotifyURL = sink.URL + "/webhooks/payments/mercadopago/tok"
	l, err := g.CreateLink(ctx, domain.ProviderMercadoPago, paymentstest.MercadoPagoToken, c)
	require.NoError(t, err)
	again, err := g.CreateLink(ctx, domain.ProviderMercadoPago, paymentstest.MercadoPagoToken, c)
	require.NoError(t, err)
	require.Equal(t, l, again, "the same idempotency key gives the same link")
	require.Equal(t, 1, fake.Creates())
	got, _ := fake.Get(l.ID)
	require.Equal(t, "1500.50", got.Amount)
	require.Equal(t, c.NotifyURL, got.NotifyURL)

	_, err = fake.Pay(l.ID)
	require.NoError(t, err)
	got, _ = fake.Get(l.ID)
	keys := app.Keys{Secret: paymentstest.MercadoPagoToken, WebhookSecret: paymentstest.MercadoPagoSecret}
	req, err := paymentstest.MercadoPagoNotice(c.NotifyURL, got.PaymentID, paymentstest.MercadoPagoSecret)
	require.NoError(t, err)
	n, ok, err := g.ReadNotice(ctx, domain.ProviderMercadoPago, keys, notice(t, req))
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, domain.Notice{PaymentID: got.PaymentID, OrderID: c.OrderID, Ref: c.IdempotencyKey, Paid: true,
		Currency: "ARS", AmountMinor: 150050}, n)

	bad, err := paymentstest.MercadoPagoNotice(c.NotifyURL, got.PaymentID, "another-secret")
	require.NoError(t, err)
	_, _, err = g.ReadNotice(ctx, domain.ProviderMercadoPago, keys, notice(t, bad))
	require.ErrorIs(t, err, app.ErrBadSignature)

	require.NoError(t, g.ExpireLink(ctx, domain.ProviderMercadoPago, paymentstest.MercadoPagoToken, l.ID))
	got, _ = fake.Get(l.ID)
	require.True(t, got.Expired)
}

func TestStripe_LinkAndNotice(t *testing.T) {
	fake, g := setup(t)
	ctx := context.Background()
	c := checkout()
	l, err := g.CreateLink(ctx, domain.ProviderStripe, paymentstest.StripeKey, c)
	require.NoError(t, err)
	got, _ := fake.Get(l.ID)
	require.Equal(t, "150050", got.Amount)
	require.Equal(t, "ars", got.Currency)

	keys := app.Keys{Secret: paymentstest.StripeKey, WebhookSecret: paymentstest.StripeSecret}
	req, err := paymentstest.StripeNotice("https://omni.example/hook", got, true, paymentstest.StripeSecret)
	require.NoError(t, err)
	n, ok, err := g.ReadNotice(ctx, domain.ProviderStripe, keys, notice(t, req))
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, domain.Notice{PaymentID: l.ID, OrderID: c.OrderID, Ref: c.IdempotencyKey, Paid: true, Currency: "ars", AmountMinor: 150050}, n)

	unpaid, err := paymentstest.StripeNotice("https://omni.example/hook", got, false, paymentstest.StripeSecret)
	require.NoError(t, err)
	n, ok, err = g.ReadNotice(ctx, domain.ProviderStripe, keys, notice(t, unpaid))
	require.NoError(t, err)
	require.True(t, ok)
	require.False(t, n.Paid)

	bad, err := paymentstest.StripeNotice("https://omni.example/hook", got, true, "whsec_other")
	require.NoError(t, err)
	_, _, err = g.ReadNotice(ctx, domain.ProviderStripe, keys, notice(t, bad))
	require.ErrorIs(t, err, app.ErrBadSignature)

	// A notice older than five minutes is refused.
	g.Now = func() time.Time { return time.Now().Add(10 * time.Minute) }
	old, err := paymentstest.StripeNotice("https://omni.example/hook", got, true, paymentstest.StripeSecret)
	require.NoError(t, err)
	_, _, err = g.ReadNotice(ctx, domain.ProviderStripe, keys, notice(t, old))
	require.ErrorIs(t, err, app.ErrBadSignature)
	g.Now = time.Now

	require.NoError(t, g.ExpireLink(ctx, domain.ProviderStripe, paymentstest.StripeKey, l.ID))
	_, err = fake.Pay(l.ID)
	require.Error(t, err, "an expired link cannot be paid")
}

func TestUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
	defer srv.Close()
	g := payments.New(srv.Client(), srv.URL, srv.URL)
	_, err := g.CreateLink(context.Background(), domain.ProviderStripe, "sk", checkout())
	require.True(t, errors.Is(err, domain.ErrProviderUnavailable))
}
