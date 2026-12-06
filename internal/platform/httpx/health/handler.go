package health

import (
	"context"
	"net/http"

	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// Pinger checks a dependency. It must respect the context deadline.
type Pinger func(ctx context.Context) error

// Probes implements the generated StrictServerInterface for the platform tag.
type Probes struct {
	ping Pinger
}

// NewProbes returns the probes. ping is the readiness check (the database).
func NewProbes(ping Pinger) *Probes { return &Probes{ping: ping} }

var _ StrictServerInterface = (*Probes)(nil)

// GetHealthz is liveness: it never touches dependencies.
func (h *Probes) GetHealthz(context.Context, GetHealthzRequestObject) (GetHealthzResponseObject, error) {
	return GetHealthz200JSONResponse{Status: Ok}, nil
}

// GetReadyz is readiness: 503 when the database does not answer in time.
func (h *Probes) GetReadyz(ctx context.Context, _ GetReadyzRequestObject) (GetReadyzResponseObject, error) {
	if err := h.ping(ctx); err != nil {
		p := httpx.NewProblem(http.StatusServiceUnavailable)
		return GetReadyz503ApplicationProblemPlusJSONResponse{Type: p.Type, Title: p.Title, Status: p.Status}, nil
	}
	return GetReadyz200JSONResponse{Status: Ok}, nil
}
