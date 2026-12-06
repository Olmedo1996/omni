package app

import (
	"context"
	"errors"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// Development user. It exists only when APP_ENV=development (spec 0001, 0003 §5).
const (
	DevUserEmail       = "dev@omni.local"
	DevUserDisplayName = "Dev"
)

// EnsureDevUser creates or completes dev@omni.local: verified, with a local identity
// whose password is DevUserPassword. It computes a new hash only when the stored one
// does not match, so a restart costs one verification. Idempotent and safe to run from
// several processes at once.
func (s *Service) EnsureDevUser(ctx context.Context) (domain.User, error) {
	var u domain.User
	var ident LocalIdentity
	hasIdentity := true
	err := s.global(ctx, "ensure_dev_user.read", func(ctx context.Context) error {
		var err error
		u, err = s.d.Users.UpsertDevUser(ctx, domain.User{ID: s.d.IDs.New(), Email: DevUserEmail, DisplayName: DevUserDisplayName}, s.now())
		if err != nil {
			return err
		}
		ident, err = s.d.Identities.GetLocal(ctx, u.ID)
		if errors.Is(err, domain.ErrUserNotFound) {
			hasIdentity = false
			return nil
		}
		return err
	})
	if err != nil {
		return domain.User{}, err
	}
	if hasIdentity {
		if ok, _, err := s.d.Hasher.Verify(ctx, s.d.DevUserPassword, ident.PasswordHash); err == nil && ok {
			return u, nil
		}
	}
	hash, err := s.d.Hasher.Hash(ctx, s.d.DevUserPassword)
	if err != nil {
		return domain.User{}, err
	}
	err = s.global(ctx, "ensure_dev_user.write", func(ctx context.Context) error {
		if !hasIdentity {
			return s.d.Identities.InsertLocal(ctx, s.d.IDs.New(), u.ID, hash, s.now())
		}
		return s.d.Identities.SetPassword(ctx, u.ID, hash, s.now())
	})
	return u, err
}
