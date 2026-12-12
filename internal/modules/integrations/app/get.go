package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Get returns a connection of the company of ctx without its configuration or any
// secret, in the transaction of ctx. domain.ErrNotFound for one of another company.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (domain.Connection, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return domain.Connection{}, ptenancy.ErrNoTenant
	}
	c, err := s.d.Repo.Get(ctx, tenant, id)
	if err != nil {
		return domain.Connection{}, err
	}
	c.Config = nil
	return c, nil
}
