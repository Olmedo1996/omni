package app

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Olmedo1996/omni/internal/modules/attributes/domain"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// PurgeBatch is how many rows one transaction of the cleaning changes.
const PurgeBatch = 500

// CheckTx checks a change of values against the definitions of the model, in the caller's
// transaction (contacts and conversations call it while they hold the row). The definitions are
// read FOR SHARE: a deletion or an option removal waits for the change to commit.
func (s *Service) CheckTx(ctx context.Context, model string, set map[string]json.RawMessage, unset []string) (customattrs.Changes, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return customattrs.Changes{}, ptenancy.ErrNoTenant
	}
	if len(set)+len(unset) > MaxChangesPerRequest {
		return customattrs.Changes{}, &customattrs.TooManyChangesError{}
	}
	m := domain.Model(model)
	if !m.Valid() {
		return customattrs.Changes{}, fmt.Errorf("attributes: model %q", model)
	}
	defs, err := s.d.Repo.OfModelForShare(ctx, tenant, m)
	if err != nil {
		return customattrs.Changes{}, err
	}
	byKey := make(map[string]domain.Definition, len(defs))
	for _, d := range defs {
		byKey[d.Key] = d
	}
	return Check(byKey, set, unset)
}

// TypesTx gives the type and the option ids of each attribute of the model, in the caller's
// transaction (the filter of lists uses it).
func (s *Service) TypesTx(ctx context.Context, model string) (map[string]customattrs.Field, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return nil, ptenancy.ErrNoTenant
	}
	m := domain.Model(model)
	if !m.Valid() {
		return nil, fmt.Errorf("attributes: model %q", model)
	}
	defs, err := s.d.Repo.List(ctx, tenant, &m)
	if err != nil {
		return nil, err
	}
	out := make(map[string]customattrs.Field, len(defs))
	for _, d := range defs {
		f := customattrs.Field{Type: string(d.Type), Name: d.Name, RequiredToResolve: d.RequiredToResolve, ResolveInboxes: d.ResolveInboxes}
		for _, o := range d.Options {
			f.Options = append(f.Options, o.ID)
		}
		out[d.Key] = f
	}
	return out, nil
}

// PurgeValues removes the values of a deleted definition, a batch per transaction, until none is
// left. The company comes from the job's metadata, never from its arguments. Each batch takes
// the company row lock and stops if the key was defined again: Create takes the same lock and
// refuses while values are left, so a new attribute never loses a value to an old cleaning.
func (s *Service) PurgeValues(ctx context.Context, p Purge) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != p.TenantID {
		return domain.ErrJobTenantMismatch
	}
	for {
		var n int64
		err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
			if err := s.d.Tenants.LockTenantTx(ctx); err != nil {
				return err
			}
			again, err := s.d.Repo.ExistsKey(ctx, p.TenantID, p.Model, p.Key)
			if err != nil || again {
				return err
			}
			n, err = s.d.Values.Purge(ctx, p.Model, p.Key, PurgeBatch)
			return err
		})
		if err != nil {
			return err
		}
		if n < PurgeBatch {
			return nil
		}
	}
}
