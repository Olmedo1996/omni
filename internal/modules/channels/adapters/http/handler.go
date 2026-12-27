// Package http serves the webhooks of providers: POST /webhooks/{provider}/{token}. It is
// outside the OpenAPI contract (the body is the provider's, not ours) and outside the
// session middlewares: the token in the URL and the provider's signature are the
// authentication.
package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	nethttp "net/http"

	"github.com/go-chi/chi/v5"

	"github.com/Olmedo1996/omni/internal/modules/channels/app"
	"github.com/Olmedo1996/omni/internal/modules/channels/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// MaxBodyBytes bounds a webhook body.
const MaxBodyBytes = 1 << 20

// Receiver is the use case (*app.Service).
type Receiver interface {
	Receive(ctx context.Context, provider, token string, header nethttp.Header, body []byte) (app.Received, error)
	Handshake(ctx context.Context, provider, token string, query map[string][]string) (string, error)
}

// Mount registers the webhook route on r.
func Mount(r chi.Router, s Receiver, logger *slog.Logger) {
	r.Post("/webhooks/{provider}/{token}", handle(s, logger))
	r.Get("/webhooks/{provider}/{token}", handshake(s, logger))
}

// handshake answers a provider's check of the URL (spec 0020: Meta's hub.challenge) with
// the challenge as plain text.
func handshake(s Receiver, logger *slog.Logger) nethttp.HandlerFunc {
	return func(w nethttp.ResponseWriter, r *nethttp.Request) {
		out, err := s.Handshake(r.Context(), chi.URLParam(r, "provider"), chi.URLParam(r, "token"), r.URL.Query())
		if err != nil {
			httpx.WriteError(w, r, logger, toHTTP(err))
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// The adapter only returns a short challenge without markup characters, served as
		// text/plain with nosniff.
		_, _ = io.WriteString(w, out) //nolint:gosec // see above
	}
}

func handle(s Receiver, logger *slog.Logger) nethttp.HandlerFunc {
	return func(w nethttp.ResponseWriter, r *nethttp.Request) {
		body, err := io.ReadAll(nethttp.MaxBytesReader(w, r.Body, MaxBodyBytes))
		if err != nil {
			var tooBig *nethttp.MaxBytesError
			if errors.As(err, &tooBig) {
				httpx.WriteError(w, r, logger, httpx.NewError(nethttp.StatusRequestEntityTooLarge, "payload_too_large", ""))
				return
			}
			httpx.WriteError(w, r, logger, httpx.BadRequest(""))
			return
		}
		got, err := s.Receive(r.Context(), chi.URLParam(r, "provider"), chi.URLParam(r, "token"), r.Header, body)
		if err != nil {
			httpx.WriteError(w, r, logger, toHTTP(err))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if got.Answer != nil {
			_, _ = w.Write(got.Answer)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]int{"events": got.Events, "duplicates": got.Duplicates})
	}
}

// toHTTP translates the errors of Receive. An unknown token and an unknown provider are
// the same 404 as any unknown route, so nothing can be probed.
func toHTTP(err error) error {
	var rl *domain.RateLimitedError
	switch {
	case errors.Is(err, domain.ErrUnknownWebhook):
		return httpx.NotFound()
	case errors.Is(err, domain.ErrUnauthorized):
		return httpx.Unauthorized()
	case errors.Is(err, domain.ErrHandshakeRefused):
		return httpx.Forbidden()
	case errors.Is(err, domain.ErrMalformed):
		return httpx.BadRequest("")
	case errors.As(err, &rl):
		return httpx.RateLimited(rl.RetryAfter)
	}
	return httpx.ServiceUnavailable(err)
}
