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

// List returns the connections of ids that exist for the company, with their
// configuration (not secrets), in the transaction of ctx. For the inbox lists: one read
// instead of one per inbox. The caller decides who may see the configuration.
func (s *Service) List(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]domain.Connection, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return nil, ptenancy.ErrNoTenant
	}
	out := make(map[uuid.UUID]domain.Connection, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	cs, err := s.d.Repo.ListByIDs(ctx, tenant, ids)
	if err != nil {
		return nil, err
	}
	for _, c := range cs {
		out[c.ID] = c
	}
	return out, nil
}
