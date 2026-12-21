// Package app holds the use cases of saved views (spec 0038).
package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/views/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/listfilter"
)

// RatePolicy limits changes of views per person (spec 0038 §7): 30 per minute.
const RatePolicy = "views_write_user"

// Actor is the person of the request in their active company. Admin may share views.
type Actor struct {
	TenantID, UserID uuid.UUID
	Admin            bool
}

// Authorizer checks the request: every member reads and keeps views.
type Authorizer interface {
	Authorize(ctx context.Context) (Actor, error)
}

// TxRunner opens the transaction of the company of ctx (*tx.Runner).
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
}

// Tenants is what the module needs from tenancy.
type Tenants interface {
	LockTenantTx(ctx context.Context) error
}

// Limiter spends one event of a policy for a value (the person).
type Limiter interface {
	Allow(ctx context.Context, policy, value string) (bool, time.Duration)
}

// RateLimitedError says the person changes views too fast.
type RateLimitedError struct{ RetryAfter time.Duration }

func (e *RateLimitedError) Error() string { return "views: rate limited" }

// Publisher announces in the transaction of ctx that the shared views of the company changed.
type Publisher interface {
	ViewsChanged(ctx context.Context) error
}

// Repository is the persistence of views, in the transaction of ctx.
type Repository interface {
	List(ctx context.Context, tenant, user uuid.UUID, typ string) ([]domain.View, error)
	GetForUpdate(ctx context.Context, tenant, id uuid.UUID) (domain.View, error)
	CountPersonal(ctx context.Context, tenant, user uuid.UUID) (int, error)
	CountShared(ctx context.Context, tenant uuid.UUID) (int, error)
	// Insert and Update return domain.ErrNameTaken when the name is taken.
	Insert(ctx context.Context, v domain.View, now time.Time) (domain.View, error)
	Update(ctx context.Context, v domain.View, now time.Time) (domain.View, error)
	Delete(ctx context.Context, tenant, id uuid.UUID) error
}

// Deps are the ports of the use cases.
type Deps struct {
	Auth      Authorizer
	Tx        TxRunner
	Repo      Repository
	Tenants   Tenants
	Limiter   Limiter
	Publisher Publisher
	Clock     clock.Clock
	IDs       id.Generator
	Logger    *slog.Logger
}

// Service holds the use cases.
type Service struct{ d Deps }

// NewService returns the use cases over d.
func NewService(d Deps) *Service { return &Service{d: d} }

func (s *Service) allow(ctx context.Context, a Actor) error {
	if s.d.Limiter == nil {
		return nil
	}
	if ok, retry := s.d.Limiter.Allow(ctx, RatePolicy, a.UserID.String()); !ok {
		return &RateLimitedError{RetryAfter: retry}
	}
	return nil
}

// List returns the person's views of a list and the shared ones.
func (s *Service) List(ctx context.Context, typ string) ([]domain.View, error) {
	a, err := s.d.Auth.Authorize(ctx)
	if err != nil {
		return nil, err
	}
	if !domain.ValidType(typ) {
		return nil, &domain.ValidationError{Fields: []domain.FieldError{{Field: "type", Code: "invalid"}}}
	}
	var out []domain.View
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.d.Repo.List(ctx, a.TenantID, a.UserID, typ)
		return err
	})
	return out, err
}

// Create saves a view: personal, or shared with the company by an admin. The company row lock
// makes the limits exact; the unique indexes decide the name.
func (s *Service) Create(ctx context.Context, typ, name string, f listfilter.Filter, shared bool) (domain.View, error) {
	a, err := s.d.Auth.Authorize(ctx)
	if err != nil {
		return domain.View{}, err
	}
	if shared && !a.Admin {
		return domain.View{}, domain.ErrForbidden
	}
	if !domain.ValidType(typ) {
		return domain.View{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "type", Code: "invalid"}}}
	}
	if name, err = domain.CheckName(name); err != nil {
		return domain.View{}, err
	}
	if err := checkFilter(f); err != nil {
		return domain.View{}, err
	}
	if err := s.allow(ctx, a); err != nil {
		return domain.View{}, err
	}
	v := domain.View{ID: s.d.IDs.New(), TenantID: a.TenantID, Type: typ, Name: name, Filter: toDomain(f), CreatedBy: a.UserID}
	if !shared {
		uid := a.UserID
		v.OwnerID = &uid
	}
	var out domain.View
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.d.Tenants.LockTenantTx(ctx); err != nil {
			return err
		}
		var n, limit int
		var err error
		if shared {
			n, err = s.d.Repo.CountShared(ctx, a.TenantID)
			limit = domain.MaxShared
		} else {
			n, err = s.d.Repo.CountPersonal(ctx, a.TenantID, a.UserID)
			limit = domain.MaxPersonal
		}
		if err != nil {
			return err
		}
		if n >= limit {
			return domain.ErrLimitReached
		}
		if out, err = s.d.Repo.Insert(ctx, v, s.d.Clock.Now()); err != nil {
			return err
		}
		return s.changed(ctx, a, out, "view.shared")
	})
	return out, err
}

// Update renames a view or changes its filter. A shared view only an admin changes; a personal
// one only its owner (anybody else's is not found).
func (s *Service) Update(ctx context.Context, id uuid.UUID, name *string, f *listfilter.Filter) (domain.View, error) {
	a, err := s.d.Auth.Authorize(ctx)
	if err != nil {
		return domain.View{}, err
	}
	if name != nil {
		n, err := domain.CheckName(*name)
		if err != nil {
			return domain.View{}, err
		}
		name = &n
	}
	if f != nil {
		if err := checkFilter(*f); err != nil {
			return domain.View{}, err
		}
	}
	if err := s.allow(ctx, a); err != nil {
		return domain.View{}, err
	}
	var out domain.View
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		v, err := s.writable(ctx, a, id)
		if err != nil {
			return err
		}
		if name != nil {
			v.Name = *name
		}
		if f != nil {
			v.Filter = toDomain(*f)
		}
		if out, err = s.d.Repo.Update(ctx, v, s.d.Clock.Now()); err != nil {
			return err
		}
		return s.changed(ctx, a, out, "view.shared_updated")
	})
	return out, err
}

// Delete removes a view, with the same rules as Update.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	a, err := s.d.Auth.Authorize(ctx)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		v, err := s.writable(ctx, a, id)
		if err != nil {
			return err
		}
		if err := s.d.Repo.Delete(ctx, a.TenantID, id); err != nil {
			return err
		}
		return s.changed(ctx, a, v, "view.shared_deleted")
	})
}

func (s *Service) writable(ctx context.Context, a Actor, id uuid.UUID) (domain.View, error) {
	v, err := s.d.Repo.GetForUpdate(ctx, a.TenantID, id)
	if err != nil {
		return domain.View{}, err
	}
	switch {
	case v.OwnerID != nil && *v.OwnerID != a.UserID:
		return domain.View{}, domain.ErrNotFound // somebody else's personal view does not exist for this person
	case v.OwnerID == nil && !a.Admin:
		return domain.View{}, domain.ErrForbidden
	}
	return v, nil
}

// changed announces a change of a shared view to the company and writes it to the security log
// (spec 0038 §10). A personal view changes nothing for anybody else.
func (s *Service) changed(ctx context.Context, a Actor, v domain.View, action string) error {
	if !v.Shared() {
		return nil
	}
	s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "views event",
		slog.String("action", action), slog.String("result", "ok"),
		slog.String("tenant_id", a.TenantID.String()), slog.String("actor_user_id", a.UserID.String()),
		slog.String("view_id", v.ID.String()))
	return s.d.Publisher.ViewsChanged(ctx)
}

// checkFilter checks the shape and the limits of a filter to store. Its fields are checked when
// a list applies it: a view keeps working when an attribute it names is deleted, and says so.
func checkFilter(f listfilter.Filter) error {
	if len(f.Conditions) > listfilter.MaxConditions {
		return &listfilter.Error{Index: -1, Reason: "too_many_conditions"}
	}
	for i, c := range f.Conditions {
		if c.Field == "" || c.Op == "" {
			return &listfilter.Error{Index: i, Reason: "required"}
		}
		if len(c.Values) > listfilter.MaxValues {
			return &listfilter.Error{Index: i, Reason: "too_many_values"}
		}
		for _, v := range c.Values {
			if len(v) > listfilter.MaxValueLen {
				return &listfilter.Error{Index: i, Reason: "invalid_value"}
			}
		}
	}
	return nil
}

// toDomain copies a parsed filter into what a view stores.
func toDomain(f listfilter.Filter) domain.Filter {
	out := domain.Filter{Conditions: make([]domain.Condition, len(f.Conditions))}
	for i, c := range f.Conditions {
		out.Conditions[i] = domain.Condition(c)
	}
	return out
}
