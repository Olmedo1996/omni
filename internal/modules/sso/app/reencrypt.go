package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/sso/domain"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// reencryptLot is how many providers one short transaction seals again.
const reencryptLot = 100

// Reencrypt seals again, with the active key of the keyring, the client secret of every
// provider sealed with another key (spec 0023 §4): one company at a time, in batches of
// short transactions with FOR UPDATE SKIP LOCKED. A secret that cannot be opened is logged
// and left. It returns how many secrets it sealed again.
func (s *Service) Reencrypt(ctx context.Context) (int, error) {
	if s.d.Keyring == nil {
		return 0, domain.ErrKeyringMissing
	}
	var tenants []uuid.UUID
	if err := s.d.Tx.WithoutTenant(ctx, "sso.reencrypt_secrets.tenants", func(ctx context.Context) (err error) {
		tenants, err = s.d.Repo.TenantIDs(ctx)
		return err
	}); err != nil {
		return 0, fmt.Errorf("sso: list companies: %w", err)
	}
	current := s.d.Keyring.CurrentID()
	total := 0
	for _, t := range tenants {
		for {
			var done, seen int
			err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t), func(ctx context.Context) error {
				rows, err := s.d.Repo.StaleSecrets(ctx, t, current, reencryptLot)
				if err != nil {
					return err
				}
				seen = len(rows)
				for _, r := range rows {
					ok, err := s.resealSecret(ctx, t, r)
					if err != nil {
						return err
					}
					if ok {
						done++
					}
				}
				return nil
			})
			if err != nil {
				return total, fmt.Errorf("sso: re-encrypt: %w", err)
			}
			total += done
			// A short batch is the last one; a batch with no progress has only secrets that
			// cannot be opened, which the next pass would return again.
			if seen < reencryptLot || done == 0 {
				break
			}
		}
	}
	if total > 0 {
		s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "security event", slog.String("event", "sso.secrets_reencrypted"),
			slog.Int("rows", total), slog.Int("key_id", int(current)))
	}
	return total, nil
}

func (s *Service) resealSecret(ctx context.Context, tenant uuid.UUID, r StaleSecret) (bool, error) {
	aad := credcrypt.AAD(tenant, r.ID, aadClientSecret)
	secret, err := s.d.Keyring.Open(r.SecretEnc, aad, r.KeyID)
	if err != nil {
		reason := "decrypt"
		if errors.Is(err, credcrypt.ErrUnknownKey) {
			reason = "unknown_key"
		}
		s.d.Logger.LogAttrs(ctx, slog.LevelError, "sso: cannot re-encrypt a client secret",
			slog.String("tenant_id", tenant.String()), slog.String("provider_id", r.ID.String()),
			slog.Int("key_id", int(r.KeyID)), slog.String("reason", reason))
		return false, nil
	}
	enc, keyID, err := s.d.Keyring.Seal(secret, aad)
	if err != nil {
		return false, errors.New("sso: cannot seal the client secret again")
	}
	return s.d.Repo.ResealSecret(ctx, tenant, r, enc, keyID)
}
