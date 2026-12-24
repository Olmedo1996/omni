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

// Sending is what an outbound adapter needs of an active connection: its account, its
// configuration, its decrypted credentials and their state (spec 0020). The caller must
// not log or store Credentials.
type Sending struct {
	Connection  domain.Connection
	Credentials map[string]string
}

// SendingCredentials returns the account and credentials of an active connection of the
// company in ctx. It opens its own short transaction; ctx must have none, so the caller
// can then call the provider without holding it. domain.ErrNotFound when the connection
// is not active or belongs to another company.
func (s *Service) SendingCredentials(ctx context.Context, id uuid.UUID) (Sending, error) {
	return s.sending(ctx, id, nil)
}

// sending is SendingCredentials with a check of the connection before its credentials
// are opened: an error of check is returned as it is.
func (s *Service) sending(ctx context.Context, id uuid.UUID, check func(domain.Connection) error) (Sending, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return Sending{}, ptenancy.ErrNoTenant
	}
	var out Sending
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.Get(ctx, tenant, id)
		if err != nil {
			return err
		}
		if !c.Active() {
			return domain.ErrNotFound
		}
		if check != nil {
			if err := check(c); err != nil {
				return err
			}
		}
		sealed, err := s.d.Repo.Sealed(ctx, tenant, id)
		if err != nil {
			return err
		}
		creds, err := s.open(tenant, id, sealed)
		if err != nil {
			return err
		}
		// Version and state are those of the credentials just read: a rejection is then
		// recorded against exactly these (MarkCredentialsInvalid).
		c.CredentialsState, c.CredentialsVersion = sealed.State, sealed.Version
		out = Sending{Connection: c, Credentials: creds}
		return nil
	})
	if err != nil {
		return Sending{}, err
	}
	return out, nil
}

func (s *Service) open(tenant, id uuid.UUID, sealed Sealed) (map[string]string, error) {
	plain, err := s.d.Keyring.Open(sealed.CredentialsEnc, credcrypt.AAD(tenant, id, purposeCredentials), sealed.KeyID)
	if err != nil {
		return nil, fmt.Errorf("integrations: cannot open the credentials: %s", errorKind(err))
	}
	var creds map[string]string
	if err := json.Unmarshal(plain, &creds); err != nil {
		return nil, errors.New("integrations: damaged credentials")
	}
	return creds, nil
}

// MarkCredentialsInvalid records that the provider rejected the credentials of version
// (spec 0020 §6). Only the first rejection of that version changes the connection, and a
// rejection of credentials replaced since changes nothing; it reports whether it changed
// the state. It opens its own transaction; ctx must have none.
func (s *Service) MarkCredentialsInvalid(ctx context.Context, id uuid.UUID, version int32) (bool, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return false, ptenancy.ErrNoTenant
	}
	var (
		changed  bool
		provider string
	)
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.Get(ctx, tenant, id)
		if err != nil {
			return err
		}
		provider = c.Provider
		changed, err = s.d.Repo.MarkCredentialsInvalid(ctx, tenant, id, version, s.now())
		return err
	})
	if err != nil {
		return false, err
	}
	if changed {
		s.event(ctx, "connection.credentials_invalid", "ok", tenant, id, provider)
	}
	return changed, nil
}

// ReplaceCredentialsTx stores new credentials of the same account for an active
// connection, in the transaction of ctx, and makes them valid again. The webhook token
// does not change. p must be verified by the caller first, outside the transaction.
//
// Errors: domain.ErrNotFound; domain.ErrNotActive if the connection is disconnected;
// domain.ErrExternalIDMismatch if p is another account.
func (s *Service) ReplaceCredentialsTx(ctx context.Context, id uuid.UUID, p Prepared) (domain.Connection, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return domain.Connection{}, ptenancy.ErrNoTenant
	}
	c, err := s.d.Repo.Get(ctx, tenant, id)
	if err != nil {
		return domain.Connection{}, err
	}
	switch {
	case !c.Active():
		return domain.Connection{}, domain.ErrNotActive
	case c.Provider != p.provider || c.ExternalID != p.account.ExternalID:
		return domain.Connection{}, domain.ErrExternalIDMismatch
	}
	plain, err := json.Marshal(p.account.Credentials)
	if err != nil {
		return domain.Connection{}, errors.New("integrations: cannot encode credentials")
	}
	enc, keyID, err := s.d.Keyring.Seal(plain, credcrypt.AAD(tenant, id, purposeCredentials))
	if err != nil {
		return domain.Connection{}, fmt.Errorf("integrations: %w", err)
	}
	ok, err = s.d.Repo.ReplaceCredentials(ctx, Replacement{
		ID: id, TenantID: tenant, ExternalID: c.ExternalID, Config: p.account.Config,
		CredentialsEnc: enc, KeyID: keyID, Now: s.now(),
	})
	switch {
	case err != nil:
		return domain.Connection{}, err
	case !ok:
		return domain.Connection{}, domain.ErrNotActive
	}
	s.event(ctx, "connection.credentials_replaced", "ok", tenant, id, c.Provider)
	// Spec 0023: new credentials get their health checked now, not at the next round.
	if err := s.queueCheckTx(ctx, tenant, id); err != nil {
		return domain.Connection{}, err
	}
	c.Config, c.CredentialsState, c.CredentialsVersion = nil, domain.CredentialsOK, c.CredentialsVersion+1
	return c, nil
}

// PrepareReplacement validates new credentials for an active connection of the company,
// with no network, against the configuration it already has: only the credentials change,
// never the account (spec 0020 §7). The result goes to Verify and then to
// ReplaceCredentialsTx. Its short transaction ends before this returns.
//
// Errors: domain.ErrNotFound; domain.ErrNotActive; domain.ErrUnknownProvider if the
// provider is no longer registered; a *domain.ValidationError for the credentials.
func (s *Service) PrepareReplacement(ctx context.Context, id uuid.UUID, credentials map[string]string) (Prepared, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return Prepared{}, ptenancy.ErrNoTenant
	}
	var c domain.Connection
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		c, err = s.d.Repo.Get(ctx, tenant, id)
		return err
	})
	if err != nil {
		return Prepared{}, err
	}
	if !c.Active() {
		return Prepared{}, domain.ErrNotActive
	}
	p, ok := s.d.Registry.Lookup(c.Provider)
	if !ok {
		return Prepared{}, domain.ErrUnknownProvider
	}
	// The stored configuration also holds what the provider described (display name…):
	// only the declared fields go back to the provider.
	config := map[string]string{}
	for _, f := range p.Fields() {
		if v, ok := c.Config[f.Key]; ok && f.Kind == domain.KindConfig {
			config[f.Key] = v
		}
	}
	if err := domain.ValidateFields(p.Fields(), config, credentials); err != nil {
		return Prepared{}, err
	}
	acct, err := p.Normalize(config, credentials)
	if err != nil {
		return Prepared{}, err
	}
	if acct.ExternalID != c.ExternalID {
		return Prepared{}, domain.ErrExternalIDMismatch
	}
	return Prepared{provider: c.Provider, account: acct}, nil
}

// RenewCredentials stores renewed OAuth tokens of an active connection of the company in
// ctx (spec 0044 §6). In one transaction it locks the connection and opens what it holds:
// if keep says those credentials are still the ones the renewal started from, next is
// sealed in their place (same version, same state) and returned; otherwise another
// renewal or a reconnection got there first, nothing is written and the stored ones are
// returned. It opens its own transaction; ctx must have none, and the renewal at the
// provider happens before, outside it. domain.ErrNotFound when the connection is not
// active.
func (s *Service) RenewCredentials(ctx context.Context, id uuid.UUID, keep func(stored map[string]string) bool, next map[string]string) (map[string]string, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return nil, ptenancy.ErrNoTenant
	}
	var out map[string]string
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		sealed, err := s.d.Repo.LockSealed(ctx, tenant, id)
		if err != nil {
			return err
		}
		stored, err := s.open(tenant, id, sealed)
		if err != nil {
			return err
		}
		if !keep(stored) {
			out = stored
			return nil
		}
		plain, err := json.Marshal(next)
		if err != nil {
			return errors.New("integrations: cannot encode credentials")
		}
		enc, keyID, err := s.d.Keyring.Seal(plain, credcrypt.AAD(tenant, id, purposeCredentials))
		if err != nil {
			return fmt.Errorf("integrations: %w", err)
		}
		ok, err := s.d.Repo.RenewCredentials(ctx, tenant, id, sealed.Version, enc, keyID, s.now())
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrNotFound
		}
		out = next
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
