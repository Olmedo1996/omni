// Command fakepay serves a fake Mercado Pago and Stripe for local trials (spec 0067 part 2),
// so payments can be tried without any account. Run omni with
//
//	MERCADOPAGO_API_BASE_URL=http://127.0.0.1:9096 STRIPE_API_BASE_URL=http://127.0.0.1:9096
//
// then in Settings → Catálogo connect Mercado Pago or Stripe with the keys that the fake's
// home page (http://127.0.0.1:9096) shows. Stripe sends its notices to the address pasted on
// that page, as a real Stripe account sends them to the endpoint set in its dashboard.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/catalog/adapters/payments/paymentstest"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:9096", "address to listen on")
	hook := flag.String("stripe-webhook", "", "where Stripe's notices go (can be set later on the home page)")
	flag.Parse()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))

	fake := paymentstest.New(paymentstest.Options{StripeWebhook: *hook})
	srv := &http.Server{Addr: *addr, Handler: fake, ReadHeaderTimeout: 5 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	log.Info("fake Mercado Pago and Stripe listening", "addr", *addr, "home", "http://"+*addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("fake payments stopped", "err", err)
		os.Exit(1)
	}
}
