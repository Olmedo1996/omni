package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// ReconnectTx reactivates a disconnected connection with new credentials, in the
// transaction of ctx. It reuses the row (its id is referenced elsewhere), requires the
// same provider and account, and gives it a new webhook token. The caller holds the
// inbox lock, so a concurrent archive cannot interleave.
//
// Errors: domain.ErrNotFound; domain.ErrNotDisconnected if it is active;
// domain.ErrExternalIDMismatch if p is another account; *domain.AccountInUseError if
// another active connection took the account since it was disconnected (the caller must
// then roll back the transaction).
func (s *Service) ReconnectTx(ctx context.Context, id uuid.UUID, p Prepared) (domain.Connection, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return domain.Connection{}, ptenancy.ErrNoTenant
	}
	c, err := s.d.Repo.Get(ctx, tenant, id)
	if err != nil {
		return domain.Connection{}, err
	}
	switch {
	case c.Active():
		return domain.Connection{}, domain.ErrNotDisconnected
	case c.Provider != p.provider || c.ExternalID != p.account.ExternalID:
		return domain.Connection{}, domain.ErrExternalIDMismatch
	}
	set, err := s.seal(tenant, id, p.account)
	if err != nil {
		return domain.Connection{}, err
	}
	now := s.now()
	ok, err = s.d.Repo.Reactivate(ctx, Reactivation{
		ID: id, TenantID: tenant, Config: p.account.Config, CredentialsEnc: set.credentials,
		WebhookTokenEnc: set.webhook, WebhookTokenHash: set.hash, KeyID: set.keyID, Now: now,
	})
	switch {
	case errors.Is(err, domain.ErrAccountInUse):
		return domain.Connection{}, s.inUse(ctx, tenant, c.Provider, c.ExternalID)
	case err != nil:
		return domain.Connection{}, err
	case !ok:
		return domain.Connection{}, domain.ErrNotDisconnected
	}
	s.event(ctx, "connection.reconnected", "ok", tenant, id, c.Provider)
	s.Record(ctx, c.Provider, "reconnected", "ok")
	c.Status, c.CredentialsSet, c.ConnectedAt, c.DisconnectedAt, c.Config = domain.StatusActive, true, &now, nil, nil
	return c, nil
}
