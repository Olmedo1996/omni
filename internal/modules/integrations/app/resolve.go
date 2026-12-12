package app

import (
	"context"

	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// ResolveWebhook finds the active connection a webhook token belongs to (spec 0010
// serves /webhooks/{provider}/{token}). It opens its own transaction for the company the
// token carries. A malformed token is rejected before any database work; a token that
// matches nothing, belongs to a disconnected connection or names another company all
// give domain.ErrNotFound, so the caller cannot tell them apart. ctx has no transaction.
func (s *Service) ResolveWebhook(ctx context.Context, token string) (domain.Connection, error) {
	tenant, hash, err := domain.ParseToken(token)
	if err != nil {
		return domain.Connection{}, err
	}
	var out domain.Connection
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, tenant), func(ctx context.Context) error {
		var err error
		out, err = s.d.Repo.ActiveByWebhookHash(ctx, tenant, hash)
		return err
	})
	if err != nil {
		return domain.Connection{}, err
	}
	out.Config = nil
	return out, nil
}
