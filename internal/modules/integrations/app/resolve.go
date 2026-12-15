package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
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
		out, err = s.lookupWebhook(ctx, tenant, hash)
		return err
	})
	if err != nil {
		return domain.Connection{}, err
	}
	out.Config = nil
	return out, nil
}

// ResolveWebhookSecrets is ResolveWebhook plus the decrypted credentials of the
// connection, in the same transaction: the receiver of a webhook needs the secret to
// verify its signature before it stores anything (spec 0010). The credentials never leave
// the caller's memory: it must not log or store them. A connection whose secrets cannot be
// decrypted (unknown key) gives an error without data, not ErrNotFound.
func (s *Service) ResolveWebhookSecrets(ctx context.Context, token string) (domain.Connection, map[string]string, error) {
	tenant, hash, err := domain.ParseToken(token)
	if err != nil {
		return domain.Connection{}, nil, err
	}
	var (
		out   domain.Connection
		creds map[string]string
	)
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, tenant), func(ctx context.Context) error {
		c, err := s.lookupWebhook(ctx, tenant, hash)
		if err != nil {
			return err
		}
		sealed, err := s.d.Repo.Sealed(ctx, tenant, c.ID)
		if err != nil {
			return err
		}
		plain, err := s.d.Keyring.Open(sealed.CredentialsEnc, credcrypt.AAD(tenant, c.ID, purposeCredentials), sealed.KeyID)
		if err != nil {
			return fmt.Errorf("integrations: cannot open the credentials: %s", errorKind(err))
		}
		if err := json.Unmarshal(plain, &creds); err != nil {
			return errors.New("integrations: damaged credentials")
		}
		out = c
		return nil
	})
	if err != nil {
		return domain.Connection{}, nil, err
	}
	out.Config = nil
	return out, creds, nil
}

// lookupWebhook finds the connection of a token hash in the transaction of ctx. The first
// webhook that uses the new token after a rotation ends the previous one (spec 0023 §4):
// the provider already sends to the new URL.
func (s *Service) lookupWebhook(ctx context.Context, tenant uuid.UUID, hash []byte) (domain.Connection, error) {
	now := s.now()
	c, err := s.d.Repo.ActiveByWebhookHash(ctx, tenant, hash, now)
	if err != nil {
		return domain.Connection{}, err
	}
	if c.HasPreviousToken && !c.ViaPreviousToken && s.d.Health != nil {
		if _, err := s.d.Health.ClearPreviousToken(ctx, tenant, c.ID, now, true); err != nil {
			return domain.Connection{}, err
		}
		s.event(ctx, "connection.previous_token_ended", "ok", tenant, c.ID, c.Provider)
	}
	c.HasPreviousToken = false
	return c, nil
}
