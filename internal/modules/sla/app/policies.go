package app

import (
	"context"
	"errors"
	"time"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/sla/domain"
)

// Policies lists the company's policies; archived ones too when asked (§3: everybody sees
// them, to understand the label of a conversation).
func (s *Service) Policies(ctx context.Context, archived bool) ([]domain.Policy, error) {
	if _, err := s.d.Auth.Member(ctx); err != nil {
		return nil, err
	}
	var out []domain.Policy
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.d.Repo.ListPolicies(ctx, archived)
		return err
	})
	return out, err
}

// CreatePolicy stores a new policy (administrators).
func (s *Service) CreatePolicy(ctx context.Context, p domain.Policy) (domain.Policy, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Policy{}, err
	}
	if p, err = p.Normalize(); err != nil {
		return domain.Policy{}, err
	}
	p.ID = s.d.IDs.New()
	var out domain.Policy
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		if out, err = s.d.Repo.InsertPolicy(ctx, a.TenantID, p, a.UserID); err != nil {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "sla.created", TargetType: audit.TargetSLA, TargetID: out.ID, TargetLabel: out.Name,
			Changes: audit.DiffValues(domain.Policy{}, out, policySkip)})
	})
	return out, err
}

// policySkip are the fields of a policy the audit log leaves out.
var policySkip = []string{"id", "version", "archived_at", "created_at"}

// UpdatePolicy changes a policy whose version is p.Version (§15 P3: the conversations that
// already have it keep the targets they were given).
func (s *Service) UpdatePolicy(ctx context.Context, p domain.Policy) (domain.Policy, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return domain.Policy{}, err
	}
	n, err := p.Normalize()
	if err != nil {
		return domain.Policy{}, err
	}
	var out domain.Policy
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		cur, err := s.d.Repo.GetPolicy(ctx, p.ID)
		if err != nil {
			return err
		}
		if cur.Version != p.Version {
			return domain.ErrVersionConflict
		}
		if out, err = s.d.Repo.UpdatePolicy(ctx, n); err != nil {
			return err
		}
		if ch := audit.DiffValues(cur, out, policySkip); len(ch) > 0 {
			return audit.Record(ctx, audit.Event{Action: "sla.updated", TargetType: audit.TargetSLA, TargetID: out.ID, TargetLabel: out.Name, Changes: ch})
		}
		return nil
	})
	return out, err
}

// ArchivePolicy hides a policy from new applications; the conversations that have it keep it
// until their cycle ends. restore brings it back.
func (s *Service) ArchivePolicy(ctx context.Context, id uuid.UUID, restore bool) (domain.Policy, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return domain.Policy{}, err
	}
	var at *time.Time
	if !restore {
		now := s.d.Clock.Now()
		at = &now
	}
	var out domain.Policy
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		cur, err := s.d.Repo.GetPolicy(ctx, id)
		if err != nil {
			return err
		}
		if out, err = s.d.Repo.SetArchived(ctx, id, at); err != nil {
			return err
		}
		if (cur.ArchivedAt == nil) == (out.ArchivedAt == nil) {
			return nil
		}
		action := "sla.archived"
		if restore {
			action = "sla.restored"
		}
		return audit.Record(ctx, audit.Event{Action: action, TargetType: audit.TargetSLA, TargetID: id, TargetLabel: out.Name})
	})
	return out, err
}

// PolicyUsable reports whether a policy exists and is not archived, in the transaction of ctx.
func (s *Service) PolicyUsable(ctx context.Context, id uuid.UUID) (bool, error) {
	p, err := s.d.Repo.GetPolicy(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return p.ArchivedAt == nil, nil
}
