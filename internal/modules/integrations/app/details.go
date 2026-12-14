package app

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Details returns the connection with its configuration and webhook URL, in the
// transaction of ctx. It is for administrators only: the caller checks the permission.
// If the webhook token cannot be decrypted (unknown key, damaged blob) the URL is empty
// and an error is logged without data: the page still works and an operator is told.
func (s *Service) Details(ctx context.Context, id uuid.UUID) (domain.Details, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return domain.Details{}, ptenancy.ErrNoTenant
	}
	c, err := s.d.Repo.Get(ctx, tenant, id)
	if err != nil {
		return domain.Details{}, err
	}
	d := domain.Details{Connection: c}
	if !c.Active() {
		return d, nil
	}
	sealed, err := s.d.Repo.Sealed(ctx, tenant, id)
	if err != nil {
		return domain.Details{}, err
	}
	token, err := s.d.Keyring.Open(sealed.WebhookTokenEnc, credcrypt.AAD(tenant, id, purposeWebhook), sealed.KeyID)
	if err != nil {
		s.d.Logger.LogAttrs(ctx, slog.LevelError, "integrations: cannot open the webhook token",
			slog.String("tenant_id", tenant.String()), slog.String("connection_id", id.String()),
			slog.String("provider", c.Provider), slog.Int("key_id", int(sealed.KeyID)), slog.String("reason", errorKind(err)))
		return d, nil
	}
	d.WebhookURL = s.d.PublicURL + "/webhooks/" + c.Provider + "/" + string(token)
	if s.d.Registry.Capabilities(c.Provider).WebhookVerification {
		d.VerifyToken = string(token)
	}
	return d, nil
}

func errorKind(err error) string {
	if err == credcrypt.ErrUnknownKey {
		return "unknown_key"
	}
	return "decrypt"
}
