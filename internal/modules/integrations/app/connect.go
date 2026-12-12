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

// sealed is everything of a connection that is stored encrypted or hashed.
type sealedSet struct {
	credentials, webhook, hash []byte
	keyID                      int16
}

// seal encrypts the credentials and a new webhook token for the connection id of the
// company, and returns what to store. The token is also returned so a caller that must
// show it can; ConnectTx does not.
func (s *Service) seal(tenant, connection uuid.UUID, a domain.Account) (sealedSet, error) {
	raw := make([]byte, 32)
	if _, err := s.d.Random.Read(raw); err != nil {
		return sealedSet{}, errors.New("integrations: no randomness")
	}
	token, err := domain.NewToken(tenant, raw)
	if err != nil {
		return sealedSet{}, err
	}
	plain, err := json.Marshal(a.Credentials)
	if err != nil {
		return sealedSet{}, errors.New("integrations: cannot encode credentials")
	}
	cred, keyID, err := s.d.Keyring.Seal(plain, credcrypt.AAD(tenant, connection, purposeCredentials))
	if err != nil {
		return sealedSet{}, fmt.Errorf("integrations: %w", err)
	}
	tok, tokKey, err := s.d.Keyring.Seal([]byte(token), credcrypt.AAD(tenant, connection, purposeWebhook))
	if err != nil || tokKey != keyID {
		return sealedSet{}, errors.New("integrations: cannot encrypt the webhook token")
	}
	return sealedSet{credentials: cred, webhook: tok, hash: domain.HashToken(token), keyID: keyID}, nil
}

// ConnectTx stores a prepared and verified account as an active connection, in the
// transaction of ctx (the caller opened it, locked the company and will create the
// inbox in the same transaction). No network here. When the account is already
// connected it returns *domain.AccountInUseError: with the connection id if it is a
// connection of this company, with the zero id if it belongs to another one.
func (s *Service) ConnectTx(ctx context.Context, p Prepared, createdBy uuid.UUID) (domain.Connection, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return domain.Connection{}, ptenancy.ErrNoTenant
	}
	connID := s.d.IDs.New()
	set, err := s.seal(tenant, connID, p.account)
	if err != nil {
		return domain.Connection{}, err
	}
	now := s.now()
	inserted, err := s.d.Repo.Insert(ctx, NewConnection{
		ID: connID, TenantID: tenant, CreatedBy: createdBy,
		Provider: p.provider, ExternalID: p.account.ExternalID, Config: p.account.Config,
		CredentialsEnc: set.credentials, WebhookTokenEnc: set.webhook, WebhookTokenHash: set.hash,
		KeyID: set.keyID, Now: now,
	})
	if err != nil {
		return domain.Connection{}, err
	}
	if !inserted {
		return domain.Connection{}, s.inUse(ctx, tenant, p.provider, p.account.ExternalID)
	}
	s.event(ctx, "connection.created", "ok", tenant, connID, p.provider)
	s.Record(ctx, p.provider, "created", "ok")
	return domain.Connection{
		ID: connID, TenantID: tenant, Provider: p.provider, ExternalID: p.account.ExternalID,
		Status: domain.StatusActive, CredentialsSet: true, ConnectedAt: &now, CreatedAt: now,
	}, nil
}

// inUse builds the error for an account that is taken. The company's own row, if it
// exists, is visible through row level security; another company's is not, and the
// answer then carries no id.
func (s *Service) inUse(ctx context.Context, tenant uuid.UUID, provider, externalID string) error {
	own, err := s.d.Repo.ActiveByAccount(ctx, tenant, provider, externalID)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		own = uuid.Nil
	case err != nil:
		return err
	}
	s.event(ctx, "connection.account_conflict", "conflict", tenant, own, provider)
	return &domain.AccountInUseError{ConnectionID: own}
}
