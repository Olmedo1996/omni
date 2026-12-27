package http

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Olmedo1996/omni/internal/modules/campaigns/app"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
)

// Rate limit policies of the public unsubscribe routes (spec 0059 PR 2).
const (
	PolicyUnsubscribeRead  = "campaigns_unsubscribe_read"
	PolicyUnsubscribeWrite = "campaigns_unsubscribe_write"
)

// Limits are the policies of the public routes, per client IP.
func Limits() map[string]ratelimit.Limit {
	return map[string]ratelimit.Limit{
		PolicyUnsubscribeRead:  {Rate: 60, Period: time.Minute},
		PolicyUnsubscribeWrite: {Rate: 20, Period: time.Minute},
	}
}

// Limiter spends one event of value under a policy.
type Limiter interface {
	Allow(ctx context.Context, policy, value string) (allowed bool, retryAfter time.Duration)
}

// Public serves the unsubscribe links of campaign mails, without a session: the token of the
// link is the only key.
type Public struct {
	Svc            *app.Service
	Limiter        Limiter
	TrustedProxies []netip.Prefix
	Logger         *slog.Logger
}

// maxBody bounds a one-click post ("List-Unsubscribe=One-Click").
const maxBody = 1 << 10

// Mount registers GET and POST /api/public/v1/unsubscribe/{token}. GET only reads, so a link
// scanner that opens the mail's link unsubscribes nobody; POST is the page's button and the
// one-click post of a mail client (RFC 8058).
func (p *Public) Mount(r chi.Router) {
	r.Get(app.UnsubscribeAPIPath+"{token}", p.get)
	r.Post(app.UnsubscribeAPIPath+"{token}", p.post)
}

type unsubscription struct {
	Unsubscribed bool `json:"unsubscribed"`
}

func (p *Public) get(w http.ResponseWriter, r *http.Request) {
	if !p.allow(w, r, PolicyUnsubscribeRead) {
		return
	}
	u, err := p.Svc.UnsubscribeStatus(r.Context(), chi.URLParam(r, "token"))
	if err != nil {
		p.fail(w, r, err)
		return
	}
	p.json(w, unsubscription{Unsubscribed: u.Unsubscribed})
}

func (p *Public) post(w http.ResponseWriter, r *http.Request) {
	if !p.allow(w, r, PolicyUnsubscribeWrite) {
		return
	}
	// The body (a form with List-Unsubscribe=One-Click, or nothing) says nothing more: the
	// token is the whole request.
	_, _ = io.Copy(io.Discard, http.MaxBytesReader(w, r.Body, maxBody))
	u, err := p.Svc.Unsubscribe(r.Context(), chi.URLParam(r, "token"))
	if err != nil {
		p.fail(w, r, err)
		return
	}
	p.json(w, unsubscription{Unsubscribed: u.Unsubscribed})
}

func (p *Public) allow(w http.ResponseWriter, r *http.Request, policy string) bool {
	if p.Limiter == nil {
		return true
	}
	ok, retry := p.Limiter.Allow(r.Context(), policy, "ip:"+httpx.ClientIP(r, p.TrustedProxies).String())
	if !ok {
		p.fail(w, r, httpx.RateLimited(retry))
	}
	return ok
}

func (p *Public) fail(w http.ResponseWriter, r *http.Request, err error) {
	httpx.WriteError(w, r, p.Logger, ToHTTP(err))
}

func (p *Public) json(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(v)
}
