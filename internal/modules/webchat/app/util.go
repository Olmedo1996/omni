package app

import (
	"context"
	"strings"

	"github.com/google/uuid"

	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

func trim(s string) string { return strings.TrimSpace(s) }

func withTenant(ctx context.Context, t uuid.UUID) context.Context {
	return ptenancy.WithTenantID(ctx, t)
}
