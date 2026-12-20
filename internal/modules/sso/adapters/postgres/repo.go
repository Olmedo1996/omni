// Package postgres implements the sso persistence port with sqlc. Every query runs in
// the transaction of the context (tx.From): company tables in tx.WithTenant (RLS),
// sso_domain_routes and the company list in any transaction.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Olmedo1996/omni/internal/modules/sso/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/sso/app"
	"github.com/Olmedo1996/omni/internal/modules/sso/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds every query so a dead database answers fast.
const QueryTimeout = 2 * time.Second

// Repo implements app.Repo.
type Repo struct{}

var _ app.Repo = Repo{}

func run[T any](ctx context.Context, what string, notFound error, fn func(ctx context.Context, q *sqlcgen.Queries) (T, error)) (T, error) {
	t, err := tx.From(ctx)
	if err != nil {
		var zero T
		return zero, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	v, err := fn(ctx, sqlcgen.New(t))
	switch {
	case err == nil:
		return v, nil
	case notFound != nil && errors.Is(err, pgx.ErrNoRows):
		return v, notFound
	}
	return v, fmt.Errorf("sso: %s: %w", what, err)
}

func optional(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

func deref(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.Nil
	}
	return *id
}

type providerRow struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	Kind              string
	DisplayName       string
	Issuer            string
	ClientID          string
	ClientSecretEnc   []byte
	ClientSecretKeyID int16
	SecretUpdatedAt   time.Time
	Scopes            []string
	GroupsClaim       string
	HostedDomain      string
	Status            string
	TestedAt          *time.Time
	Version           int32
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

func toProvider(r providerRow) app.Provider {
	return app.Provider{
		ID: r.ID, TenantID: r.TenantID, Kind: domain.Kind(r.Kind), DisplayName: r.DisplayName, Issuer: r.Issuer,
		ClientID: r.ClientID, SecretEnc: r.ClientSecretEnc, SecretKeyID: r.ClientSecretKeyID,
		SecretUpdatedAt: r.SecretUpdatedAt, Scopes: r.Scopes, GroupsClaim: r.GroupsClaim, HostedDomain: r.HostedDomain,
		Status: domain.Status(r.Status), TestedAt: r.TestedAt, Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

// InsertProvider stores a new draft provider.
func (Repo) InsertProvider(ctx context.Context, p app.Provider, now time.Time) error {
	_, err := run(ctx, "insert provider", nil, func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.InsertProvider(ctx, sqlcgen.InsertProviderParams{
			ID: p.ID, TenantID: p.TenantID, Kind: string(p.Kind), DisplayName: p.DisplayName, Issuer: p.Issuer,
			ClientID: p.ClientID, ClientSecretEnc: p.SecretEnc, ClientSecretKeyID: p.SecretKeyID, Now: now,
			Scopes: p.Scopes, GroupsClaim: p.GroupsClaim, HostedDomain: p.HostedDomain, CreatedBy: optional(p.CreatedBy),
		})
	})
	if isUnique(err) {
		return domain.ErrDuplicate
	}
	return err
}

// ListProviders returns the company's providers, oldest first.
func (Repo) ListProviders(ctx context.Context, tenantID uuid.UUID) ([]app.Provider, error) {
	return run(ctx, "list providers", nil, func(ctx context.Context, q *sqlcgen.Queries) ([]app.Provider, error) {
		rows, err := q.ListProviders(ctx, tenantID)
		out := make([]app.Provider, len(rows))
		for i, r := range rows {
			out[i] = toProvider(providerRow(r))
		}
		return out, err
	})
}

// GetProvider returns one provider or domain.ErrNotFound.
func (Repo) GetProvider(ctx context.Context, tenantID, id uuid.UUID) (app.Provider, error) {
	return run(ctx, "get provider", domain.ErrNotFound, func(ctx context.Context, q *sqlcgen.Queries) (app.Provider, error) {
		r, err := q.GetProvider(ctx, sqlcgen.GetProviderParams{TenantID: tenantID, ID: id})
		return toProvider(providerRow(r)), err
	})
}

// CountProviders counts the company's providers.
func (Repo) CountProviders(ctx context.Context, tenantID uuid.UUID) (int64, error) {
	return run(ctx, "count providers", nil, func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.CountProviders(ctx, tenantID)
	})
}

// UpdateProvider writes p when its version is current.
func (Repo) UpdateProvider(ctx context.Context, p app.Provider, now time.Time) (int32, bool, error) {
	v, err := run(ctx, "update provider", nil, func(ctx context.Context, q *sqlcgen.Queries) (int32, error) {
		return q.UpdateProvider(ctx, sqlcgen.UpdateProviderParams{
			DisplayName: p.DisplayName, Issuer: p.Issuer, ClientID: p.ClientID, ClientSecretEnc: p.SecretEnc,
			ClientSecretKeyID: p.SecretKeyID, SecretUpdatedAt: p.SecretUpdatedAt, Scopes: p.Scopes,
			GroupsClaim: p.GroupsClaim, HostedDomain: p.HostedDomain, Status: string(p.Status), TestedAt: p.TestedAt,
			Now: now, TenantID: p.TenantID, ID: p.ID, Version: p.Version,
		})
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return 0, false, nil
	case isUnique(err):
		return 0, false, domain.ErrDuplicate
	case err != nil:
		return 0, false, err
	}
	return v, true, nil
}

// MarkProviderTested records a successful test login.
func (Repo) MarkProviderTested(ctx context.Context, tenantID, id uuid.UUID, now time.Time) error {
	_, err := run(ctx, "mark provider tested", nil, func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.MarkProviderTested(ctx, sqlcgen.MarkProviderTestedParams{TenantID: tenantID, ID: id, Now: now})
	})
	return err
}

// DeleteProvider deletes a provider at version.
func (Repo) DeleteProvider(ctx context.Context, tenantID, id uuid.UUID, version int32) (bool, error) {
	return run(ctx, "delete provider", nil, func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.DeleteProvider(ctx, sqlcgen.DeleteProviderParams{TenantID: tenantID, ID: id, Version: version})
		return n == 1, err
	})
}

// CountActiveTestedProviders counts the providers that show on the login page.
func (Repo) CountActiveTestedProviders(ctx context.Context, tenantID uuid.UUID) (int64, error) {
	return run(ctx, "count active providers", nil, func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.CountActiveTestedProviders(ctx, tenantID)
	})
}

func toDomain(r sqlcgen.TenantAuthDomain) app.EmailDomain {
	return app.EmailDomain{ID: r.ID, TenantID: r.TenantID, Domain: r.Domain, Token: r.VerificationToken, VerifiedAt: r.VerifiedAt, CreatedAt: r.CreatedAt}
}

// InsertDomain adds a domain; false when the company has it.
func (Repo) InsertDomain(ctx context.Context, d app.EmailDomain, now time.Time) (bool, error) {
	return run(ctx, "insert domain", nil, func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.InsertDomain(ctx, sqlcgen.InsertDomainParams{ID: d.ID, TenantID: d.TenantID, Domain: d.Domain, VerificationToken: d.Token, Now: now})
		return n == 1, err
	})
}

// ListDomains returns the company's domains.
func (Repo) ListDomains(ctx context.Context, tenantID uuid.UUID) ([]app.EmailDomain, error) {
	return run(ctx, "list domains", nil, func(ctx context.Context, q *sqlcgen.Queries) ([]app.EmailDomain, error) {
		rows, err := q.ListDomains(ctx, tenantID)
		out := make([]app.EmailDomain, len(rows))
		for i, r := range rows {
			out[i] = toDomain(r)
		}
		return out, err
	})
}

// GetDomain returns a domain or domain.ErrNotFound.
func (Repo) GetDomain(ctx context.Context, tenantID, id uuid.UUID) (app.EmailDomain, error) {
	return run(ctx, "get domain", domain.ErrNotFound, func(ctx context.Context, q *sqlcgen.Queries) (app.EmailDomain, error) {
		r, err := q.GetDomain(ctx, sqlcgen.GetDomainParams{TenantID: tenantID, ID: id})
		return toDomain(r), err
	})
}

// InsertRoute claims a verified domain for the company.
func (Repo) InsertRoute(ctx context.Context, d string, tenantID, domainID uuid.UUID) (bool, error) {
	return run(ctx, "insert domain route", nil, func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.InsertDomainRoute(ctx, sqlcgen.InsertDomainRouteParams{Domain: d, RouteTenantID: tenantID, DomainID: domainID})
		return n == 1, err
	})
}

// GetRoute returns the company that verified d.
func (Repo) GetRoute(ctx context.Context, d string) (uuid.UUID, uuid.UUID, bool, error) {
	r, err := run(ctx, "get domain route", nil, func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.GetDomainRouteRow, error) {
		return q.GetDomainRoute(ctx, d)
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return uuid.Nil, uuid.Nil, false, nil
	case err != nil:
		return uuid.Nil, uuid.Nil, false, err
	}
	return r.RouteTenantID, r.DomainID, true, nil
}

// MarkDomainVerified sets verified_at once.
func (Repo) MarkDomainVerified(ctx context.Context, tenantID, id uuid.UUID, now time.Time) error {
	_, err := run(ctx, "mark domain verified", nil, func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.MarkDomainVerified(ctx, sqlcgen.MarkDomainVerifiedParams{TenantID: tenantID, ID: id, Now: now})
	})
	return err
}

// DeleteDomain removes a domain and its route.
func (Repo) DeleteDomain(ctx context.Context, tenantID, id uuid.UUID) (bool, error) {
	return run(ctx, "delete domain", nil, func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.DeleteDomain(ctx, sqlcgen.DeleteDomainParams{TenantID: tenantID, ID: id})
		return n == 1, err
	})
}

// CountVerifiedDomains counts the company's verified domains.
func (Repo) CountVerifiedDomains(ctx context.Context, tenantID uuid.UUID) (int64, error) {
	return run(ctx, "count verified domains", nil, func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.CountVerifiedDomains(ctx, tenantID)
	})
}

// DomainVerifiedHere reports whether the company verified d.
func (Repo) DomainVerifiedHere(ctx context.Context, tenantID uuid.UUID, d string) (bool, error) {
	return run(ctx, "domain verified here", nil, func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		return q.IsDomainVerifiedHere(ctx, sqlcgen.IsDomainVerifiedHereParams{TenantID: tenantID, Domain: d})
	})
}

type settingsRow struct {
	PasswordLoginEnabled bool
	SsoOnly              bool
	SsoAppliesToAdmins   bool
	SsoSessionMaxHours   int16
	AutoProvision        bool
	DefaultRole          string
	RoleMapping          []byte
	RequireGroup         bool
	MfaRequired          bool
	Version              int32
}

func toSettings(r settingsRow) (domain.Settings, error) {
	s := domain.Settings{
		PasswordLoginEnabled: r.PasswordLoginEnabled, SSOOnly: r.SsoOnly, SSOAppliesToAdmins: r.SsoAppliesToAdmins,
		SessionMaxHours: int(r.SsoSessionMaxHours), AutoProvision: r.AutoProvision, DefaultRole: r.DefaultRole,
		RequireGroup: r.RequireGroup, MFARequired: r.MfaRequired, Version: r.Version, RoleMapping: []domain.MappingRule{},
	}
	if len(r.RoleMapping) > 0 {
		if err := json.Unmarshal(r.RoleMapping, &s.RoleMapping); err != nil {
			return s, fmt.Errorf("sso: decode role mapping: %w", err)
		}
	}
	return s, nil
}

// GetSettings returns the company's settings, or the defaults.
func (Repo) GetSettings(ctx context.Context, tenantID uuid.UUID) (domain.Settings, error) {
	r, err := run(ctx, "get settings", nil, func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.GetSettingsRow, error) {
		return q.GetSettings(ctx, tenantID)
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return domain.DefaultSettings(), nil
	case err != nil:
		return domain.Settings{}, err
	}
	return toSettings(settingsRow(r))
}

// LockSettings creates the row when missing and locks it.
func (Repo) LockSettings(ctx context.Context, tenantID uuid.UUID) (domain.Settings, error) {
	r, err := run(ctx, "lock settings", nil, func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.LockSettingsRow, error) {
		return q.LockSettings(ctx, tenantID)
	})
	if err != nil {
		return domain.Settings{}, err
	}
	return toSettings(settingsRow(r))
}

// UpdateSettings writes s at its version.
func (Repo) UpdateSettings(ctx context.Context, tenantID uuid.UUID, s domain.Settings, now time.Time) (int32, bool, error) {
	mapping, err := json.Marshal(s.RoleMapping)
	if err != nil {
		return 0, false, err
	}
	v, err := run(ctx, "update settings", nil, func(ctx context.Context, q *sqlcgen.Queries) (int32, error) {
		return q.UpdateSettings(ctx, sqlcgen.UpdateSettingsParams{
			PasswordLoginEnabled: s.PasswordLoginEnabled, SsoOnly: s.SSOOnly, SsoAppliesToAdmins: s.SSOAppliesToAdmins,
			SsoSessionMaxHours: int16(s.SessionMaxHours), //nolint:gosec // validated to 1..72 by domain.Settings
			AutoProvision:      s.AutoProvision, DefaultRole: s.DefaultRole,
			RoleMapping: mapping, RequireGroup: s.RequireGroup, MfaRequired: s.MFARequired, Now: now, TenantID: tenantID, Version: s.Version,
		})
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return 0, false, nil
	case err != nil:
		return 0, false, err
	}
	return v, true, nil
}

// InsertAttempt stores a login in flight.
func (Repo) InsertAttempt(ctx context.Context, a app.Attempt, now time.Time) error {
	_, err := run(ctx, "insert attempt", nil, func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.InsertAttempt(ctx, sqlcgen.InsertAttemptParams{
			StateHash: a.StateHash, TenantID: a.TenantID, ProviderID: a.ProviderID, NonceHash: a.NonceHash,
			PkceVerifierEnc: a.VerifierEnc, PkceKeyID: a.KeyID, Purpose: string(a.Purpose), UserID: optional(a.UserID),
			NextPath: a.Next, ExpiresAt: a.ExpiresAt, Now: now,
		})
	})
	return err
}

// ConsumeAttempt deletes and returns the unexpired attempt.
func (Repo) ConsumeAttempt(ctx context.Context, tenantID uuid.UUID, stateHash []byte, now time.Time) (app.Attempt, bool, error) {
	r, err := run(ctx, "consume attempt", nil, func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.ConsumeAttemptRow, error) {
		return q.ConsumeAttempt(ctx, sqlcgen.ConsumeAttemptParams{TenantID: tenantID, StateHash: stateHash, Now: now})
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return app.Attempt{}, false, nil
	case err != nil:
		return app.Attempt{}, false, err
	}
	return app.Attempt{
		StateHash: stateHash, TenantID: tenantID, ProviderID: r.ProviderID, NonceHash: r.NonceHash,
		VerifierEnc: r.PkceVerifierEnc, KeyID: r.PkceKeyID, Purpose: domain.Purpose(r.Purpose),
		UserID: deref(r.UserID), Next: r.NextPath,
	}, true, nil
}

// DeleteExpiredAttempts removes the company's expired attempts.
func (Repo) DeleteExpiredAttempts(ctx context.Context, tenantID uuid.UUID, before time.Time) (int64, error) {
	return run(ctx, "delete expired attempts", nil, func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.DeleteExpiredAttempts(ctx, sqlcgen.DeleteExpiredAttemptsParams{TenantID: tenantID, Before: before})
	})
}

// StaleSecrets locks, skipping rows another transaction holds, up to lim providers of the
// company whose client secret is sealed with another key than current.
func (Repo) StaleSecrets(ctx context.Context, tenantID uuid.UUID, current int16, lim int32) ([]app.StaleSecret, error) {
	return run(ctx, "list stale secrets", nil, func(ctx context.Context, q *sqlcgen.Queries) ([]app.StaleSecret, error) {
		rows, err := q.ListStaleSecretProviders(ctx, sqlcgen.ListStaleSecretProvidersParams{
			TenantID: tenantID, CurrentKeyID: current, Lim: lim,
		})
		out := make([]app.StaleSecret, 0, len(rows))
		for _, r := range rows {
			out = append(out, app.StaleSecret{ID: r.ID, SecretEnc: r.ClientSecretEnc, KeyID: r.ClientSecretKeyID, Version: r.Version})
		}
		return out, err
	})
}

// ResealSecret writes the secret sealed again; false when the row changed since it was read.
func (Repo) ResealSecret(ctx context.Context, tenantID uuid.UUID, r app.StaleSecret, enc []byte, keyID int16) (bool, error) {
	return run(ctx, "reseal secret", nil, func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.ResealProviderSecret(ctx, sqlcgen.ResealProviderSecretParams{
			ClientSecretEnc: enc, ClientSecretKeyID: keyID, TenantID: tenantID, ID: r.ID,
			OldKeyID: r.KeyID, Version: r.Version,
		})
		return n == 1, err
	})
}

// TenantIDs lists every company.
func (Repo) TenantIDs(ctx context.Context) ([]uuid.UUID, error) {
	return run(ctx, "list tenants", nil, func(ctx context.Context, q *sqlcgen.Queries) ([]uuid.UUID, error) {
		return q.ListTenantIDs(ctx)
	})
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// MFARequiringTenants returns the person's companies that require two-step sign-in (spec
// 0036). Inside tx.ForUser of userID.
func (Repo) MFARequiringTenants(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	return run(ctx, "list mfa requiring tenants", nil, func(ctx context.Context, q *sqlcgen.Queries) ([]uuid.UUID, error) {
		return q.ListMFARequiringTenants(ctx, userID)
	})
}
