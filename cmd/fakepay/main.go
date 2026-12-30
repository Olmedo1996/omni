// Command fakepay serves a fake of the payment providers for local trials: Mercado Pago and
// Stripe (spec 0067 part 2), Bancard, Pagopar and dLocal Go (spec 0068), so payments can be
// tried without any account. Run omni with the address of the providers to try, such as
//
//	MERCADOPAGO_API_BASE_URL=http://127.0.0.1:9096 BANCARD_API_BASE_URL=http://127.0.0.1:9096
//
// then in Settings → Catálogo → Cobros connect a provider with the keys that the fake's home
// page (http://127.0.0.1:9096) shows. Stripe, Bancard and Pagopar send their notices to the
// address pasted on that page, as a real account sends them to the address set in its
// dashboard. Guides: docs/guides/catalog/payments/.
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
	bancard := flag.String("bancard-confirm", "", "where Bancard's confirmations go (can be set later on the home page)")
	pagopar := flag.String("pagopar-notify", "", "where Pagopar's notices go (can be set later on the home page)")
	flag.Parse()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))

	fake := paymentstest.New(paymentstest.Options{StripeWebhook: *hook, BancardConfirm: *bancard, PagoparNotify: *pagopar})
	srv := &http.Server{Addr: *addr, Handler: fake, ReadHeaderTimeout: 5 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	log.Info("fake payment providers listening", "addr", *addr, "home", "http://"+*addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("fake payments stopped", "err", err)
		os.Exit(1)
	}
}
