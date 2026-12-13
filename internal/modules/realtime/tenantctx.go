package realtime

import (
	"context"

	"github.com/google/uuid"

	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

func tenantCtx(ctx context.Context, tenant uuid.UUID) context.Context {
	return ptenancy.WithTenantID(ctx, tenant)
}
