package app

import (
	"context"
	"errors"

	"github.com/Olmedo1996/omni/internal/modules/replies/domain"
)

// Signature returns the person's signature in the active company (spec 0080); with none
// it is empty and starts on in mail inboxes.
func (s *Service) Signature(ctx context.Context) (domain.Signature, error) {
	a, err := s.d.Auth.Authorize(ctx, PermRead)
	if err != nil {
		return domain.Signature{}, err
	}
	var out domain.Signature
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		sig, err := s.d.Repo.GetSignature(ctx, a.TenantID, a.UserID)
		if errors.Is(err, domain.ErrNotFound) {
			out = domain.Signature{DefaultOn: domain.SignEmail}
			return nil
		}
		out = sig
		return err
	})
	return out, err
}

// SaveSignature replaces the person's signature in the active company; an empty body
// takes it off. It is the person's own: any member may change theirs.
func (s *Service) SaveSignature(ctx context.Context, body string, on domain.SignDefault) (domain.Signature, error) {
	a, err := s.d.Auth.Authorize(ctx, PermRead)
	if err != nil {
		return domain.Signature{}, err
	}
	sig, err := domain.NewSignature(body, on)
	if err != nil {
		return domain.Signature{}, err
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if sig.Body == "" {
			return s.d.Repo.DeleteSignature(ctx, a.TenantID, a.UserID)
		}
		saved, err := s.d.Repo.SaveSignature(ctx, a.TenantID, a.UserID, sig, s.now())
		sig = saved
		return err
	})
	if err != nil {
		return domain.Signature{}, err
	}
	if sig.Body == "" {
		sig.DefaultOn = domain.SignEmail
	}
	return sig, nil
}
