package app

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/replies/domain"
)

// MaxListed bounds a list of replies (the composer menu asks for fewer).
const MaxListed = 1000

// ListReplies returns the shared replies and the person's own (permission replies.read).
func (s *Service) ListReplies(ctx context.Context, f ListFilter) ([]domain.Reply, error) {
	a, err := s.d.Auth.Authorize(ctx, PermRead)
	if err != nil {
		return nil, err
	}
	switch f.Scope {
	case "":
		f.Scope = "all"
	case "all", "shared", "mine":
	default:
		return nil, &domain.ValidationError{Fields: []domain.FieldError{{Field: "scope", Code: "invalid"}}}
	}
	f.Q = strings.TrimSpace(f.Q)
	if f.Limit <= 0 || f.Limit > MaxListed {
		f.Limit = MaxListed
	}
	var out []domain.Reply
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.d.Repo.ListReplies(ctx, a.TenantID, a.UserID, f)
		return err
	})
	return out, err
}

// CreateReply adds a canned reply: a personal one (replies.write_own) or a shared one
// (replies.manage). The company row lock makes the limits exact; the unique indexes decide
// the shortcut.
func (s *Service) CreateReply(ctx context.Context, scope domain.Scope, shortcut, title, body string, options *domain.Options) (domain.Reply, error) {
	a, err := s.d.Auth.Authorize(ctx, PermWriteOwn)
	if err != nil {
		return domain.Reply{}, err
	}
	owner, limit, err := ownerFor(a, scope, domain.MaxPersonalReplies, domain.MaxSharedReplies)
	if err != nil {
		return domain.Reply{}, err
	}
	f, err := domain.NewReplyFields(shortcut, title, body, options)
	if err != nil {
		return domain.Reply{}, err
	}
	id := s.d.IDs.New()
	var out domain.Reply
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.d.Tenants.LockTenantTx(ctx); err != nil {
			return err
		}
		n, err := s.d.Repo.CountReplies(ctx, a.TenantID, owner)
		if err != nil {
			return err
		}
		if n >= limit {
			return domain.ErrLimitReached
		}
		out, err = s.d.Repo.InsertReply(ctx, a.TenantID, id, owner, a.UserID, f, s.now())
		if err == nil && owner == nil {
			s.log(ctx, "canned_reply.created", a, id)
		}
		return err
	})
	return out, err
}

// UpdateReply changes a canned reply at the version the person read.
func (s *Service) UpdateReply(ctx context.Context, id uuid.UUID, version int32, shortcut, title, body string, options *domain.Options) (domain.Reply, error) {
	a, err := s.d.Auth.Authorize(ctx, PermWriteOwn)
	if err != nil {
		return domain.Reply{}, err
	}
	f, err := domain.NewReplyFields(shortcut, title, body, options)
	if err != nil {
		return domain.Reply{}, err
	}
	var out domain.Reply
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		r, err := s.d.Repo.GetReply(ctx, a.TenantID, id, a.UserID)
		if err != nil {
			return err
		}
		if r.OwnerID == nil && !a.Manager {
			return domain.ErrForbidden
		}
		if r.Version != version {
			return domain.ErrVersionConflict
		}
		out, err = s.d.Repo.UpdateReply(ctx, a.TenantID, id, a.UserID, version, f, s.now())
		if err == nil && r.OwnerID == nil {
			s.log(ctx, "canned_reply.updated", a, id)
		}
		return err
	})
	return out, err
}

// DeleteReply removes a canned reply.
func (s *Service) DeleteReply(ctx context.Context, id uuid.UUID) error {
	a, err := s.d.Auth.Authorize(ctx, PermWriteOwn)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		r, err := s.d.Repo.GetReply(ctx, a.TenantID, id, a.UserID)
		if err != nil {
			return err
		}
		if r.OwnerID == nil && !a.Manager {
			return domain.ErrForbidden
		}
		if err := s.d.Repo.DeleteReply(ctx, a.TenantID, id); err != nil {
			return err
		}
		if r.OwnerID == nil {
			s.log(ctx, "canned_reply.deleted", a, id)
		}
		return nil
	})
}

// ownerFor returns the owner of a new row of the scope (nil = shared) and its limit. A
// shared one needs replies.manage.
func ownerFor(a Actor, scope domain.Scope, personalMax, sharedMax int) (*uuid.UUID, int, error) {
	switch scope {
	case domain.ScopePersonal:
		uid := a.UserID
		return &uid, personalMax, nil
	case domain.ScopeShared:
		if !a.Manager {
			return nil, 0, domain.ErrForbidden
		}
		return nil, sharedMax, nil
	}
	return nil, 0, &domain.ValidationError{Fields: []domain.FieldError{{Field: "scope", Code: "invalid"}}}
}
