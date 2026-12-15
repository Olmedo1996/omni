package app

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

var registrations, _ = meter.Int64Counter("omni.webhook.registrations",
	metric.WithDescription("Registrations of a webhook at the provider by provider and result (registered|url_rejected|credentials_rejected|unavailable)."))

// WebhookURL is the public URL of a webhook token of the provider.
func (s *Service) WebhookURL(provider, token string) string {
	return s.d.PublicURL + "/webhooks/" + provider + "/" + token
}

// RegisterWebhook registers the webhook of an active connection of the company at its
// provider and records the result on the connection (spec 0021 §5.1). It reads the
// credentials and the webhook token in a short transaction, calls the provider with none
// open (ctx must carry none) and records the result in another one, only if the
// credentials are still the ones it read. A refusal of the provider is not an error: it is
// the returned registration. When the provider says the credentials no longer work, they
// are marked invalid as a failed send would (spec 0020 §6).
//
// Errors: domain.ErrNotFound; domain.ErrNotActive; domain.ErrUnsupported when the provider
// does not register webhooks.
func (s *Service) RegisterWebhook(ctx context.Context, id uuid.UUID) (domain.WebhookRegistration, error) {
	if _, inTx, _ := tx.Scope(ctx); inTx {
		return domain.WebhookRegistration{}, errors.New("integrations: RegisterWebhook called inside a transaction")
	}
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return domain.WebhookRegistration{}, ptenancy.ErrNoTenant
	}
	var (
		conn      domain.Connection
		acct      domain.Account
		url       string
		version   int32
		registrar domain.WebhookRegistrar
	)
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.Get(ctx, tenant, id)
		if err != nil {
			return err
		}
		if !c.Active() {
			return domain.ErrNotActive
		}
		p, ok := s.d.Registry.Lookup(c.Provider)
		if !ok {
			return domain.ErrUnsupported
		}
		r, ok := p.(domain.WebhookRegistrar)
		if !ok || !domain.CapabilitiesOf(p).WebhookRegistration {
			return domain.ErrUnsupported
		}
		sealed, err := s.d.Repo.Sealed(ctx, tenant, id)
		if err != nil {
			return err
		}
		creds, err := s.open(tenant, id, sealed)
		if err != nil {
			return err
		}
		token, err := s.d.Keyring.Open(sealed.WebhookTokenEnc, credcrypt.AAD(tenant, id, purposeWebhook), sealed.KeyID)
		if err != nil {
			return errors.New("integrations: cannot open the webhook token: " + errorKind(err))
		}
		conn, registrar, version = c, r, sealed.Version
		acct = domain.Account{ExternalID: c.ExternalID, Config: c.Config, Credentials: creds}
		url = s.WebhookURL(c.Provider, string(token))
		return nil
	})
	if err != nil {
		return domain.WebhookRegistration{}, err
	}

	cctx, cancel := context.WithTimeout(ctx, VerifyTimeout)
	rerr := registrar.RegisterWebhook(cctx, acct, url)
	cancel()

	now := s.now()
	reg := domain.WebhookRegistration{State: domain.WebhookRegistered, At: &now}
	var rej *domain.RejectedError
	switch {
	case rerr == nil:
	case errors.As(rerr, &rej) && rej.Code == domain.WebhookURLRejected:
		reg.State, reg.Code = domain.WebhookFailed, domain.WebhookURLRejected
	case errors.Is(rerr, domain.ErrRejected):
		reg.State, reg.Code = domain.WebhookFailed, domain.WebhookCredentialsRejected
	default:
		reg.State, reg.Code = domain.WebhookFailed, domain.WebhookUnavailable
	}
	result := string(reg.State)
	if reg.Code != "" {
		result = reg.Code
	}
	registrations.Add(ctx, 1, metric.WithAttributes(attribute.String("provider", conn.Provider), attribute.String("result", result)))

	var invalidated bool
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		saved, err := s.d.Repo.SetWebhookState(ctx, tenant, id, version, reg, now)
		if err != nil {
			return err
		}
		// Spec 0023: a new registration gets the health checked now (webhook_moved clears).
		if saved {
			if err := s.queueCheckTx(ctx, tenant, id); err != nil {
				return err
			}
		}
		if reg.Code == domain.WebhookCredentialsRejected {
			var err error
			invalidated, err = s.d.Repo.MarkCredentialsInvalid(ctx, tenant, id, version, now)
			return err
		}
		return nil
	})
	if err != nil {
		return domain.WebhookRegistration{}, err
	}
	s.event(ctx, "connection.webhook_registered", result, tenant, id, conn.Provider)
	if invalidated {
		s.event(ctx, "connection.credentials_invalid", "ok", tenant, id, conn.Provider)
	}
	return reg, nil
}
