// Package app holds the use cases of company API keys (spec 0043): create, list and revoke
// them, and find the key of a request.
package app

import (
	"context"
	"io"
	"log/slog"
	"time"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/apikeys/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Actor is who manages the keys: an administrator of the company.
type Actor struct {
	TenantID uuid.UUID
	UserID   uuid.UUID
}

// Authorizer checks integrations.manage.
type Authorizer interface {
	Manage(ctx context.Context) (Actor, error)
}

// Tx runs fn in a transaction of the company of ctx.
type Tx interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
}

// Repository persists keys, in the transaction of ctx.
type Repository interface {
	Insert(ctx context.Context, k domain.Key, hash []byte) (domain.Key, error)
	List(ctx context.Context, since time.Time) ([]domain.Key, error)
	CountActive(ctx context.Context, now time.Time) (int, error)
	ByHash(ctx context.Context, hash []byte) (domain.Key, error)
	ByID(ctx context.Context, id uuid.UUID) (domain.Key, error)
	Revoke(ctx context.Context, id, by uuid.UUID, now time.Time) (bool, error)
	Touch(ctx context.Context, id uuid.UUID, now time.Time) error
}

// Accounts creates the account a key acts as and names who created keys (identity module).
type Accounts interface {
	CreateServiceUserTx(ctx context.Context, keyID uuid.UUID, name string) (uuid.UUID, error)
	NamesTx(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error)
}

// IDs makes ids.
type IDs interface{ New() uuid.UUID }

// Deps are what the service needs.
type Deps struct {
	Auth     Authorizer
	Tx       Tx
	Repo     Repository
	Accounts Accounts
	Clock    clock.Clock
	IDs      IDs
	Random   io.Reader
	Logger   *slog.Logger
}

// Service implements the use cases.
type Service struct{ d Deps }

// NewService wires the service.
func NewService(d Deps) *Service {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	return &Service{d: d}
}

func (s *Service) now() time.Time { return s.d.Clock.Now().UTC() }

// Listed is a key with the name of who created it.
type Listed struct {
	domain.Key
	CreatedByName string
	State         domain.State
}

// List returns the active and expired keys and those revoked in the last 30 days.
func (s *Service) List(ctx context.Context) ([]Listed, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return nil, err
	}
	var out []Listed
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		now := s.now()
		keys, err := s.d.Repo.List(ctx, now.Add(-domain.RevokedShownFor))
		if err != nil {
			return err
		}
		ids := make([]uuid.UUID, 0, len(keys))
		for _, k := range keys {
			if k.CreatedBy != nil {
				ids = append(ids, *k.CreatedBy)
			}
		}
		names, err := s.d.Accounts.NamesTx(ctx, ids)
		if err != nil {
			return err
		}
		out = make([]Listed, len(keys))
		for i, k := range keys {
			l := Listed{Key: k, State: k.StateAt(now)}
			if k.CreatedBy != nil {
				l.CreatedByName = names[*k.CreatedBy]
			}
			out[i] = l
		}
		return nil
	})
	return out, err
}

// Create makes a key and returns it with its secret, which is never shown again.
func (s *Service) Create(ctx context.Context, in domain.NewKey) (Listed, domain.Secret, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return Listed{}, "", err
	}
	in, err = in.Normalize()
	if err != nil {
		return Listed{}, "", err
	}
	secret, err := domain.NewSecret(a.TenantID, s.d.Random)
	if err != nil {
		return Listed{}, "", err
	}
	var out Listed
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		now := s.now()
		n, err := s.d.Repo.CountActive(ctx, now)
		if err != nil {
			return err
		}
		if n >= domain.MaxActive {
			return domain.ErrLimitReached
		}
		id := s.d.IDs.New()
		user, err := s.d.Accounts.CreateServiceUserTx(ctx, id, in.Name)
		if err != nil {
			return err
		}
		by := a.UserID
		k, err := s.d.Repo.Insert(ctx, domain.Key{
			ID: id, TenantID: a.TenantID, UserID: user, Name: in.Name, Hint: secret.Hint(), ReadOnly: in.ReadOnly,
			ExpiresAt: in.ExpiresAt(now), CreatedBy: &by, CreatedAt: now,
		}, secret.Hash())
		if err != nil {
			return err
		}
		names, err := s.d.Accounts.NamesTx(ctx, []uuid.UUID{by})
		if err != nil {
			return err
		}
		out = Listed{Key: k, CreatedByName: names[by], State: k.StateAt(now)}
		var expires any
		if k.ExpiresAt != nil {
			expires = k.ExpiresAt.UTC().Format(time.RFC3339)
		}
		return audit.Record(ctx, audit.Event{Action: "apikey.created", TargetType: audit.TargetAPIKey, TargetID: k.ID, TargetLabel: k.Name,
			Changes: []audit.Change{{Field: "read_only", New: k.ReadOnly}, {Field: "expires_at", New: expires}}})
	})
	if err != nil {
		return Listed{}, "", err
	}
	s.d.Logger.InfoContext(ctx, "api key created", "api_key_id", out.ID.String(), "read_only", out.ReadOnly)
	keysCreated.Add(ctx, 1)
	return out, secret, nil
}

// Revoke stops a key at once; revoking one already revoked is no error.
func (s *Service) Revoke(ctx context.Context, id uuid.UUID) error {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return err
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		done, err := s.d.Repo.Revoke(ctx, id, a.UserID, s.now())
		if err != nil {
			return err
		}
		if done {
			k, err := s.d.Repo.ByID(ctx, id)
			if err != nil {
				return err
			}
			return audit.Record(ctx, audit.Event{Action: "apikey.revoked", TargetType: audit.TargetAPIKey, TargetID: id, TargetLabel: k.Name})
		}
		_, err = s.d.Repo.ByID(ctx, id) // already revoked, or not of this company
		return err
	})
	if err == nil {
		s.d.Logger.InfoContext(ctx, "api key revoked", "api_key_id", id.String())
	}
	return err
}

// Found is the key a request came with.
type Found struct {
	KeyID, TenantID, UserID uuid.UUID
	ReadOnly                bool
}

// Authenticate finds the working key of raw; domain.ErrInvalidKey for anything else.
func (s *Service) Authenticate(ctx context.Context, raw string) (Found, error) {
	secret, tenant, err := domain.ParseSecret(raw)
	if err != nil {
		requests.Add(ctx, 1, resultAttr("invalid"))
		return Found{}, err
	}
	var k domain.Key
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, tenant), func(ctx context.Context) error {
		var err error
		if k, err = s.d.Repo.ByHash(ctx, secret.Hash()); err != nil {
			return err
		}
		now := s.now()
		if k.StateAt(now) != domain.StateActive {
			return domain.ErrInvalidKey
		}
		return s.d.Repo.Touch(ctx, k.ID, now)
	})
	switch {
	case err == domain.ErrNotFound || err == domain.ErrInvalidKey:
		requests.Add(ctx, 1, resultAttr("invalid"))
		return Found{}, domain.ErrInvalidKey
	case err != nil:
		return Found{}, err
	}
	requests.Add(ctx, 1, resultAttr("ok"))
	return Found{KeyID: k.ID, TenantID: k.TenantID, UserID: k.UserID, ReadOnly: k.ReadOnly}, nil
}
