package http

import (
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Olmedo1996/omni/internal/modules/attachments/app"
	"github.com/Olmedo1996/omni/internal/modules/attachments/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
)

// PolicyShared is the rate limit policy of the shared links, per client IP: generous, since a
// provider downloads from few addresses, but it caps guessing.
const PolicyShared = "attachments_shared"

// SharedLimit is the limit of PolicyShared.
var SharedLimit = ratelimit.Limit{Rate: 300, Period: time.Minute}

// Shared serves the shared links of spec 0074, without a session: the signed token is the only
// key.
type Shared struct {
	UC             *app.Service
	Limiter        Limiter
	TrustedProxies []netip.Prefix
	Logger         *slog.Logger
}

// Mount registers GET /api/public/v1/files/{token}.
func (p *Shared) Mount(r chi.Router) {
	r.Get(domain.SharedPath+"{token}", p.get)
}

func (p *Shared) get(w http.ResponseWriter, r *http.Request) {
	if p.Limiter != nil {
		ok, retry := p.Limiter.Allow(r.Context(), PolicyShared, "ip:"+httpx.ClientIP(r, p.TrustedProxies).String())
		if !ok {
			httpx.WriteError(w, r, p.Logger, httpx.RateLimited(retry))
			return
		}
	}
	c, err := p.UC.OpenShared(r.Context(), chi.URLParam(r, "token"))
	if err != nil {
		httpx.WriteError(w, r, p.Logger, ToHTTP(err))
		return
	}
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Robots-Tag", "noindex")
	ServeContent(w, r, c, p.Logger)
}
