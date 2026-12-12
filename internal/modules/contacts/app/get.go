package app

import (
	"context"

	"github.com/google/uuid"
)

// Get returns a contact for the API. A deleted contact is not found unless the person has
// contacts.delete.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (ContactView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermRead)
	if err != nil {
		return ContactView{}, err
	}
	var out ContactView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.GetContact(ctx, id, LockNone)
		if err != nil {
			return err
		}
		if err := visible(a, c); err != nil {
			return err
		}
		out, err = s.view(ctx, c)
		return err
	})
	return out, err
}
