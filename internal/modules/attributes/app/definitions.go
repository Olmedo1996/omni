package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/attributes/domain"
)

// newOptionID makes the stable id of a list option: 12 random hex characters.
func newOptionID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b) // never fails since Go 1.24
	return hex.EncodeToString(b)
}

// List returns the definitions of the company, of one model or all (every member).
func (s *Service) List(ctx context.Context, model *domain.Model) ([]domain.Definition, error) {
	a, err := s.d.Auth.Authorize(ctx, PermRead)
	if err != nil {
		return nil, err
	}
	if model != nil && !model.Valid() {
		return nil, &domain.ValidationError{Fields: []domain.FieldError{{Field: "model", Code: domain.CodeInvalid}}}
	}
	var out []domain.Definition
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.d.Repo.List(ctx, a.TenantID, model)
		return err
	})
	return out, err
}

// Create adds a definition (attributes.manage). The company row lock makes the limit exact and
// orders the creation after the cleaning of a deleted attribute with the same key.
func (s *Service) Create(ctx context.Context, in domain.NewDefinition) (domain.Definition, error) {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return domain.Definition{}, err
	}
	d, err := domain.CheckNew(in, newOptionID)
	if err != nil {
		return domain.Definition{}, err
	}
	d.ID, d.TenantID = s.d.IDs.New(), a.TenantID
	var out domain.Definition
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.d.Tenants.LockTenantTx(ctx); err != nil {
			return err
		}
		n, err := s.d.Repo.Count(ctx, a.TenantID, d.Model)
		if err != nil {
			return err
		}
		if n >= domain.MaxPerModel {
			return domain.ErrTooMany
		}
		exists, err := s.d.Repo.ExistsKey(ctx, a.TenantID, d.Model, d.Key)
		if err != nil {
			return err
		}
		if exists {
			return domain.ErrDuplicateKey
		}
		// A deleted attribute with this key may still have values being cleaned: they would
		// mix with the new ones, so wait until they are gone.
		left, err := s.d.Values.Count(ctx, d.Model, d.Key)
		if err != nil {
			return err
		}
		if left > 0 {
			return domain.ErrKeyBeingCleaned
		}
		if err := s.checkInboxes(ctx, d); err != nil {
			return err
		}
		out, err = s.d.Repo.Insert(ctx, d, s.d.Clock.Now())
		if err != nil {
			return err
		}
		if err := s.d.Publisher.AttributesChanged(ctx); err != nil {
			return err
		}
		s.securityEvent(ctx, "attribute.created", a, out)
		return recordDefinition(ctx, "attribute.created", domain.Definition{}, out)
	})
	return out, err
}

// Update changes the name, the description or the options of a definition at the version the
// person read (attributes.manage). Removing an option some value holds fails with an
// *domain.OptionInUseError; the definition is locked FOR UPDATE, so nobody chooses the option
// while it is checked.
func (s *Service) Update(ctx context.Context, id uuid.UUID, version int32, p domain.Patch) (domain.Definition, error) {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return domain.Definition{}, err
	}
	var out domain.Definition
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		cur, err := s.d.Repo.GetForUpdate(ctx, a.TenantID, id)
		if err != nil {
			return err
		}
		if cur.Version != version {
			return domain.ErrVersionConflict
		}
		next, removed, err := domain.Apply(cur, p, newOptionID)
		if err != nil {
			return err
		}
		if err := s.checkInboxes(ctx, next); err != nil {
			return err
		}
		if len(removed) > 0 {
			n, err := s.d.Values.CountOptions(ctx, cur.Model, cur.Key, removed)
			if err != nil {
				return err
			}
			if n > 0 {
				return &domain.OptionInUseError{Count: n}
			}
		}
		out, err = s.d.Repo.Update(ctx, next, version, s.d.Clock.Now())
		if err != nil {
			return err
		}
		if err := s.d.Publisher.AttributesChanged(ctx); err != nil {
			return err
		}
		s.securityEvent(ctx, "attribute.updated", a, out)
		return recordDefinition(ctx, "attribute.updated", cur, out)
	})
	return out, err
}

// recordDefinition writes the audit entry of a created or changed definition (spec 0050).
func recordDefinition(ctx context.Context, action string, before, after domain.Definition) error {
	ch := audit.DiffValues(before, after, []string{"id", "tenant_id", "version", "created_at", "updated_at"})
	if len(ch) == 0 {
		return nil
	}
	return audit.Record(ctx, audit.Event{Action: action, TargetType: audit.TargetAttribute, TargetID: after.ID, TargetLabel: after.Name, Changes: ch})
}

// Usage says how many values deleting the definition would remove (attributes.manage).
func (s *Service) Usage(ctx context.Context, id uuid.UUID) (int64, error) {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return 0, err
	}
	var n int64
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		d, err := s.d.Repo.Get(ctx, a.TenantID, id)
		if err != nil {
			return err
		}
		n, err = s.d.Values.Count(ctx, d.Model, d.Key)
		return err
	})
	return n, err
}

// Delete removes a definition and enqueues, in the same transaction, the cleaning of its values
// (attributes.manage). The definition is locked FOR UPDATE, so a change of values that read it
// FOR SHARE ends first; after the commit no change accepts the key.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		d, err := s.d.Repo.GetForUpdate(ctx, a.TenantID, id)
		if err != nil {
			return err
		}
		if err := s.d.Repo.Delete(ctx, a.TenantID, id); err != nil {
			return err
		}
		if err := s.d.Enqueuer.EnqueuePurge(ctx, Purge{TenantID: a.TenantID, Model: d.Model, Key: d.Key}); err != nil {
			return err
		}
		if err := s.d.Publisher.AttributesChanged(ctx); err != nil {
			return err
		}
		s.securityEvent(ctx, "attribute.deleted", a, d)
		return audit.Record(ctx, audit.Event{Action: "attribute.deleted", TargetType: audit.TargetAttribute, TargetID: d.ID, TargetLabel: d.Name})
	})
}

// checkInboxes refuses inboxes that are not of the company (spec 0053), in the transaction of ctx.
func (s *Service) checkInboxes(ctx context.Context, d domain.Definition) error {
	for _, id := range d.ResolveInboxes {
		ok, err := s.d.Values.InboxExists(ctx, id)
		if err != nil {
			return err
		}
		if !ok {
			return &domain.ValidationError{Fields: []domain.FieldError{{Field: "resolve_inbox_ids", Code: domain.CodeInvalid}}}
		}
	}
	return nil
}
