package jobs

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// tenantMiddleware puts the tenant of a job (from its metadata, written by InsertTx)
// in the worker's context. A job without tenant (a system job) runs without one.
type tenantMiddleware struct {
	river.MiddlewareDefaults
}

var _ rivertype.WorkerMiddleware = (*tenantMiddleware)(nil)

func (*tenantMiddleware) Work(ctx context.Context, job *rivertype.JobRow, doInner func(context.Context) error) error {
	var meta struct {
		TenantID string `json:"tenant_id"`
	}
	if len(job.Metadata) > 0 {
		if err := json.Unmarshal(job.Metadata, &meta); err != nil {
			return fmt.Errorf("jobs: job %d metadata: %w", job.ID, err)
		}
	}
	if meta.TenantID != "" {
		id, err := uuid.Parse(meta.TenantID)
		if err != nil || id == uuid.Nil {
			return fmt.Errorf("jobs: job %d has an invalid tenant_id", job.ID)
		}
		ctx = tenancy.WithTenantID(ctx, id)
	}
	return doInner(ctx)
}
