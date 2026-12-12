package app

import (
	"context"

	"github.com/google/uuid"

	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// DisconnectTx disconnects a connection of the company in the transaction of ctx and
// erases its credentials and webhook token. It is idempotent: disconnecting a
// disconnected connection changes nothing and is not an error. domain.ErrNotFound if the
// connection does not exist for the company.
func (s *Service) DisconnectTx(ctx context.Context, id uuid.UUID) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	c, err := s.d.Repo.Get(ctx, tenant, id)
	if err != nil {
		return err
	}
	changed, err := s.d.Repo.Disconnect(ctx, tenant, id, s.now())
	if err != nil {
		return err
	}
	if changed {
		s.event(ctx, "connection.disconnected", "ok", tenant, id, c.Provider)
		s.Record(ctx, c.Provider, "disconnected", "ok")
	}
	return nil
}
