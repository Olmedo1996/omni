// Command fakeoidc serves a fake OpenID Connect provider for local trials (spec 0022 §11),
// so company sign-in can be tried without Google, Microsoft or Keycloak. Run omni in
// development with OIDC_ALLOW_PRIVATE_NETWORK=true, then in Settings > Security > Sign-in
// add an "OIDC genérico" provider with the issuer, client id and secret this prints, and
// the domain acme.test (development verifies .test domains without DNS).
//
// The sign-in page lists the accounts; add one with
//
//	curl -X POST localhost:9097/_fake/users -d '{"sub":"u-eva","email":"eva@acme.test","email_verified":true,"name":"Eva"}'
//
// Never point a production omni at it: production refuses http issuers and private
// addresses.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/sso/ssotest"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:9097", "address to listen on")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	fake := ssotest.New(
		ssotest.User{Subject: "u-ana", Email: "ana@acme.test", EmailVerified: true, Name: "Ana Pérez", Locale: "es", Groups: []string{"omni-admins"}},
		ssotest.User{Subject: "u-beto", Email: "beto@acme.test", EmailVerified: true, Name: "Beto Gómez", Locale: "es", Groups: []string{"soporte"}},
		ssotest.User{Subject: "u-caro", Email: "caro@acme.test", EmailVerified: false, Name: "Caro Ruiz"},
		ssotest.User{Subject: "u-dani", Email: "dani@otra.test", EmailVerified: true, Name: "Dani (otra empresa)"},
	)
	issuer := "http://" + *addr
	fake.SetIssuer(issuer)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /_fake/users", func(w http.ResponseWriter, r *http.Request) {
		var u ssotest.User
		if err := json.NewDecoder(r.Body).Decode(&u); err != nil || u.Subject == "" || u.Email == "" {
			http.Error(w, `send {"sub": "u-eva", "email": "eva@acme.test", "email_verified": true, "name": "Eva"}`,
				http.StatusBadRequest)
			return
		}
		fake.AddUser(u)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /_fake/users", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(fake.Users())
	})
	mux.HandleFunc("POST /_fake/rotate-keys", func(w http.ResponseWriter, _ *http.Request) {
		fake.RotateKeys(false)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.Handle("/", fake)

	srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	fmt.Printf(`fake OIDC provider on %s
  omni: APP_ENV=development OIDC_ALLOW_PRIVATE_NETWORK=true
  Provider form: issuer=%s client_id=%s client_secret=%s
  Accounts: ana@acme.test (grupo omni-admins), beto@acme.test (soporte), caro@acme.test (correo sin verificar), dani@otra.test
`, issuer, issuer, ssotest.ClientID, ssotest.ClientSecret)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("fakeoidc stopped", "err", err)
		os.Exit(1)
	}
}
