package http

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Olmedo1996/omni/internal/modules/csat/app"
	"github.com/Olmedo1996/omni/internal/modules/csat/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
)

// Rate limit policies of the public survey routes (spec 0042 §7).
const (
	PolicyRead   = "csat_public_read"
	PolicyAnswer = "csat_public_answer"
)

// Limits are the policies of the public routes, per client IP.
func Limits() map[string]ratelimit.Limit {
	return map[string]ratelimit.Limit{
		PolicyRead:   {Rate: 60, Period: time.Minute},
		PolicyAnswer: {Rate: 20, Period: time.Minute},
	}
}

// Limiter spends one event of value under a policy.
type Limiter interface {
	Allow(ctx context.Context, policy, value string) (allowed bool, retryAfter time.Duration)
}

// Public serves the survey page's calls, without a session: the token of the link is the
// only key (§3).
type Public struct {
	Svc            *app.Service
	Limiter        Limiter
	TrustedProxies []netip.Prefix
	Logger         *slog.Logger
}

// MaxBody bounds an answer.
const MaxBody = 8 << 10

// Mount registers GET and PUT /api/public/v1/surveys/{token}.
func (p *Public) Mount(r chi.Router) {
	r.Get("/api/public/v1/surveys/{token}", p.get)
	r.Put("/api/public/v1/surveys/{token}", p.put)
}

// publicSurvey is what the page reads: the company's name, whether it still takes answers and
// the answer given. Never the conversation, the contact or the agent.
type publicSurvey struct {
	Company   string        `json:"company"`
	Open      bool          `json:"open"`
	ExpiresAt time.Time     `json:"expires_at"`
	Response  *CsatResponse `json:"response"`
}

type publicAnswer struct {
	Rating  int    `json:"rating"`
	Comment string `json:"comment"`
}

func out(v app.PublicSurvey) publicSurvey {
	return publicSurvey{Company: v.Company, Open: v.Open, ExpiresAt: v.ExpiresAt, Response: responseOut(v.Response)}
}

func (p *Public) get(w http.ResponseWriter, r *http.Request) {
	if !p.allow(w, r, PolicyRead) {
		return
	}
	v, err := p.Svc.Public(r.Context(), chi.URLParam(r, "token"))
	if err != nil {
		p.fail(w, r, err)
		return
	}
	p.json(w, http.StatusOK, out(v))
}

func (p *Public) put(w http.ResponseWriter, r *http.Request) {
	if !p.allow(w, r, PolicyAnswer) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxBody)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var a publicAnswer
	if err := dec.Decode(&a); err != nil {
		p.fail(w, r, httpx.BadRequest("The body is not valid JSON for this call."))
		return
	}
	v, err := p.Svc.AnswerPublic(r.Context(), chi.URLParam(r, "token"), domain.Answer{Rating: a.Rating, Comment: a.Comment})
	if err != nil {
		p.fail(w, r, err)
		return
	}
	p.json(w, http.StatusOK, out(v))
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

func (p *Public) json(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
