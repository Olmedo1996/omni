// Package postgres implements the tenancy persistence ports with sqlc. Every repository
// runs its queries in the transaction of the context (tx.From): company tables in
// tx.WithTenant (RLS), the user's own memberships in tx.ForUser, installation in
// tx.WithoutTenant or any of them.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/tenancy/app"
	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds every query so a dead database answers fast.
const QueryTimeout = 2 * time.Second

// run executes fn with the queries of the transaction of ctx. pgx.ErrNoRows becomes
// notFound (nil keeps it).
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
	return v, fmt.Errorf("tenancy: %s: %w", what, err)
}

func exec(ctx context.Context, what string, fn func(ctx context.Context, q *sqlcgen.Queries) error) error {
	_, err := run(ctx, what, nil, func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, fn(ctx, q)
	})
	return err
}

func optional(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

// ---- tenants ----

// Tenants is the companies repository.
type Tenants struct{}

var _ app.Tenants = Tenants{}

func toTenant(id uuid.UUID, name, locale, tz string, version int32) app.Tenant {
	return app.Tenant{ID: id, Settings: domain.Settings{Name: name, DefaultLocale: locale, TimeZone: tz}, Version: version}
}

// Insert creates a company.
func (Tenants) Insert(ctx context.Context, t app.Tenant, createdBy uuid.UUID, now time.Time) error {
	return exec(ctx, "insert tenant", func(ctx context.Context, q *sqlcgen.Queries) error {
		return q.InsertTenant(ctx, sqlcgen.InsertTenantParams{
			ID: t.ID, Name: t.Name, DefaultLocale: t.DefaultLocale, TimeZone: t.TimeZone, CreatedBy: optional(createdBy), Now: now,
		})
	})
}

// Get returns the company or domain.ErrNotFound.
func (Tenants) Get(ctx context.Context, id uuid.UUID) (app.Tenant, error) {
	return run(ctx, "get tenant", domain.ErrNotFound, func(ctx context.Context, q *sqlcgen.Queries) (app.Tenant, error) {
		r, err := q.GetTenant(ctx, id)
		return toTenant(r.ID, r.Name, r.DefaultLocale, r.TimeZone, r.Version), err
	})
}

// Lock takes the row lock of the company (FOR UPDATE).
func (Tenants) Lock(ctx context.Context, id uuid.UUID) error {
	_, err := run(ctx, "lock tenant", domain.ErrNotFound, func(ctx context.Context, q *sqlcgen.Queries) (uuid.UUID, error) {
		return q.LockTenant(ctx, id)
	})
	return err
}

// Update saves the settings if version still matches, else domain.ErrVersionConflict.
func (Tenants) Update(ctx context.Context, id uuid.UUID, version int32, s domain.Settings, now time.Time) (app.Tenant, error) {
	return run(ctx, "update tenant", domain.ErrVersionConflict, func(ctx context.Context, q *sqlcgen.Queries) (app.Tenant, error) {
		r, err := q.UpdateTenant(ctx, sqlcgen.UpdateTenantParams{
			ID: id, Version: version, Name: s.Name, DefaultLocale: s.DefaultLocale, TimeZone: s.TimeZone, Now: now,
		})
		return toTenant(r.ID, r.Name, r.DefaultLocale, r.TimeZone, r.Version), err
	})
}

// UpsertDev creates the development company if absent.
func (Tenants) UpsertDev(ctx context.Context, id uuid.UUID, name string, createdBy uuid.UUID, now time.Time) error {
	return exec(ctx, "upsert dev tenant", func(ctx context.Context, q *sqlcgen.Queries) error {
		return q.UpsertDevTenant(ctx, sqlcgen.UpsertDevTenantParams{ID: id, Name: name, CreatedBy: optional(createdBy), Now: now})
	})
}

// GetAppearance returns the company's look (spec 0057).
func (Tenants) GetAppearance(ctx context.Context, id uuid.UUID) (app.Appearance, error) {
	return run(ctx, "get tenant appearance", domain.ErrNotFound, func(ctx context.Context, q *sqlcgen.Queries) (app.Appearance, error) {
		r, err := q.GetTenantAppearance(ctx, id)
		return look(r.PrimaryColor, r.UiRadius, r.UiFontSize, r.AppearanceVersion, r.HasLogoLight, r.HasLogoDark, r.HasFavicon,
			r.ImagesVersion), err
	})
}

// UpdateAppearance saves the look if its version still matches, else domain.ErrVersionConflict.
func (Tenants) UpdateAppearance(ctx context.Context, id uuid.UUID, version int32, a domain.Appearance, now time.Time) (app.Appearance, error) {
	return run(ctx, "update tenant appearance", domain.ErrVersionConflict, func(ctx context.Context, q *sqlcgen.Queries) (app.Appearance, error) {
		r, err := q.UpdateTenantAppearance(ctx, sqlcgen.UpdateTenantAppearanceParams{
			ID: id, Version: version, PrimaryColor: a.PrimaryColor, UiRadius: a.Radius, UiFontSize: a.FontSize, Now: now,
		})
		return look(r.PrimaryColor, r.UiRadius, r.UiFontSize, r.AppearanceVersion, r.HasLogoLight, r.HasLogoDark, r.HasFavicon,
			r.ImagesVersion), err
	})
}

func look(color *string, radius, size string, version int32, light, dark, favicon bool, images int32) app.Appearance {
	return app.Appearance{Appearance: domain.Appearance{PrimaryColor: color, Radius: radius, FontSize: size}, Version: version,
		HasLogoLight: light, HasLogoDark: dark, HasFavicon: favicon, ImagesVersion: images}
}

// Image returns one image of the company's look; empty data without one.
func (Tenants) Image(ctx context.Context, id uuid.UUID, kind string) ([]byte, string, error) {
	r, err := run(ctx, "get tenant image", domain.ErrNotFound, func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.GetTenantImageRow, error) {
		return q.GetTenantImage(ctx, sqlcgen.GetTenantImageParams{ID: id, Kind: kind})
	})
	return r.Data, r.ContentType, err
}

// SetImage puts or (with nil data) removes one image of the company's look.
func (Tenants) SetImage(ctx context.Context, id uuid.UUID, kind string, data []byte, contentType string, now time.Time) error {
	n, err := run(ctx, "set tenant image", domain.ErrNotFound, func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		p := sqlcgen.SetTenantImageParams{ID: id, Kind: kind, Data: data, Now: now}
		if data != nil {
			p.ContentType = &contentType
		}
		return q.SetTenantImage(ctx, p)
	})
	if err == nil && n == 0 {
		return domain.ErrNotFound
	}
	return err
}

// ---- memberships ----

// Memberships is the memberships repository.
type Memberships struct{}

var _ app.Memberships = Memberships{}

// Insert creates the membership; false when the user was already a member.
func (Memberships) Insert(ctx context.Context, m app.Membership, now time.Time) (bool, error) {
	return run(ctx, "insert membership", nil, func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.InsertMembership(ctx, sqlcgen.InsertMembershipParams{
			TenantID: m.TenantID, UserID: m.UserID, Role: string(m.Role), Now: now, LastUsedAt: m.LastUsedAt,
		})
		return n == 1, err
	})
}

// Get returns the membership or domain.ErrNotFound.
func (Memberships) Get(ctx context.Context, tenantID, userID uuid.UUID) (app.Membership, error) {
	return run(ctx, "get membership", domain.ErrNotFound, func(ctx context.Context, q *sqlcgen.Queries) (app.Membership, error) {
		r, err := q.GetMembership(ctx, sqlcgen.GetMembershipParams{TenantID: tenantID, UserID: userID})
		return app.Membership{TenantID: r.TenantID, UserID: r.UserID, Role: domain.Role(r.Role), CreatedAt: r.CreatedAt, LastUsedAt: r.LastUsedAt,
			Custom: customRef(r.CustomRoleID, r.CustomRoleName, r.CustomRoleScope, r.CustomRolePermissions)}, err
	})
}

// List returns the members of a company, oldest first.
func (Memberships) List(ctx context.Context, tenantID uuid.UUID) ([]app.Membership, error) {
	return run(ctx, "list members", nil, func(ctx context.Context, q *sqlcgen.Queries) ([]app.Membership, error) {
		rows, err := q.ListMembers(ctx, tenantID)
		out := make([]app.Membership, len(rows))
		for i, r := range rows {
			out[i] = app.Membership{TenantID: tenantID, UserID: r.UserID, Role: domain.Role(r.Role), CreatedAt: r.CreatedAt,
				Custom: customRef(r.CustomRoleID, r.CustomRoleName, r.CustomRoleScope, r.CustomRolePermissions)}
		}
		return out, err
	})
}

// UpdateRole changes the role; false when there was no membership.
func (Memberships) UpdateRole(ctx context.Context, tenantID, userID uuid.UUID, role domain.Role, now time.Time) (bool, error) {
	return run(ctx, "update role", nil, func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.UpdateRole(ctx, sqlcgen.UpdateRoleParams{TenantID: tenantID, UserID: userID, Role: string(role), Now: now})
		return n == 1, err
	})
}

// Delete removes the membership; false when there was none.
func (Memberships) Delete(ctx context.Context, tenantID, userID uuid.UUID) (bool, error) {
	return run(ctx, "delete membership", nil, func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.DeleteMembership(ctx, sqlcgen.DeleteMembershipParams{TenantID: tenantID, UserID: userID})
		return n == 1, err
	})
}

// CountAdmins counts the admins of a company.
func (Memberships) CountAdmins(ctx context.Context, tenantID uuid.UUID) (int64, error) {
	return run(ctx, "count admins", nil, func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.CountAdmins(ctx, tenantID)
	})
}

// TouchLastUsed records that the user made the company active.
func (Memberships) TouchLastUsed(ctx context.Context, tenantID, userID uuid.UUID, now time.Time) error {
	return exec(ctx, "touch membership", func(ctx context.Context, q *sqlcgen.Queries) error {
		return q.TouchLastUsed(ctx, sqlcgen.TouchLastUsedParams{TenantID: tenantID, UserID: userID, Now: now})
	})
}

// ListMine lists the companies of userID (inside tx.ForUser).
func (Memberships) ListMine(ctx context.Context, userID uuid.UUID) ([]app.MyMembership, error) {
	return run(ctx, "list my memberships", nil, func(ctx context.Context, q *sqlcgen.Queries) ([]app.MyMembership, error) {
		rows, err := q.ListMyMemberships(ctx, userID)
		out := make([]app.MyMembership, len(rows))
		for i, r := range rows {
			out[i] = app.MyMembership{TenantID: r.ID, Name: r.Name, Role: domain.Role(r.Role), LastUsedAt: r.LastUsedAt,
				Custom: customRef(r.CustomRoleID, r.CustomRoleName, r.CustomRoleScope, r.CustomRolePermissions)}
		}
		return out, err
	})
}

// GetMine returns one company of userID (inside tx.ForUser) or domain.ErrNotFound.
func (Memberships) GetMine(ctx context.Context, userID, tenantID uuid.UUID) (app.MyMembership, error) {
	return run(ctx, "get my membership", domain.ErrNotFound, func(ctx context.Context, q *sqlcgen.Queries) (app.MyMembership, error) {
		r, err := q.GetMyMembership(ctx, sqlcgen.GetMyMembershipParams{UserID: userID, TenantID: tenantID})
		return app.MyMembership{TenantID: r.ID, Name: r.Name, Role: domain.Role(r.Role),
			Custom: customRef(r.CustomRoleID, r.CustomRoleName, r.CustomRoleScope, r.CustomRolePermissions)}, err
	})
}

// ---- invitations ----

// Invitations is the invitations repository.
type Invitations struct{}

var _ app.Invitations = Invitations{}

func toInvitation(r sqlcgen.GetInvitationRow) app.Invitation {
	return app.Invitation{
		ID: r.ID, TenantID: r.TenantID, Email: r.Email, Role: domain.Role(r.Role), InvitedBy: r.InvitedBy,
		ExpiresAt: r.ExpiresAt, LastSentAt: r.LastSentAt, AcceptedAt: r.AcceptedAt, RevokedAt: r.RevokedAt, CreatedAt: r.CreatedAt,
	}
}

// Insert creates an open invitation; false when the email already has one.
func (Invitations) Insert(ctx context.Context, inv app.Invitation, now time.Time) (bool, error) {
	return run(ctx, "insert invitation", nil, func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.InsertInvitation(ctx, sqlcgen.InsertInvitationParams{
			ID: inv.ID, TenantID: inv.TenantID, Email: inv.Email, Role: string(inv.Role), InvitedBy: inv.InvitedBy, ExpiresAt: inv.ExpiresAt, Now: now,
		})
		return n == 1, err
	})
}

// RevokeExpiredOpen revokes the expired open invitation of email.
func (Invitations) RevokeExpiredOpen(ctx context.Context, tenantID uuid.UUID, email string, now time.Time) error {
	return exec(ctx, "revoke expired invitation", func(ctx context.Context, q *sqlcgen.Queries) error {
		return q.RevokeExpiredOpen(ctx, sqlcgen.RevokeExpiredOpenParams{TenantID: tenantID, Email: email, Now: now})
	})
}

// Get returns the invitation or domain.ErrNotFound.
func (Invitations) Get(ctx context.Context, tenantID, id uuid.UUID) (app.Invitation, error) {
	return run(ctx, "get invitation", domain.ErrNotFound, func(ctx context.Context, q *sqlcgen.Queries) (app.Invitation, error) {
		r, err := q.GetInvitation(ctx, sqlcgen.GetInvitationParams{TenantID: tenantID, ID: id})
		return toInvitation(r), err
	})
}

// ListOpen lists the invitations neither accepted nor revoked, newest first.
func (Invitations) ListOpen(ctx context.Context, tenantID uuid.UUID) ([]app.Invitation, error) {
	return run(ctx, "list invitations", nil, func(ctx context.Context, q *sqlcgen.Queries) ([]app.Invitation, error) {
		rows, err := q.ListOpenInvitations(ctx, tenantID)
		out := make([]app.Invitation, len(rows))
		for i, r := range rows {
			out[i] = toInvitation(sqlcgen.GetInvitationRow(r))
		}
		return out, err
	})
}

// GetPendingByTokenHash returns the open, unexpired invitation of hash or
// domain.ErrInvalidToken.
func (Invitations) GetPendingByTokenHash(ctx context.Context, tenantID uuid.UUID, hash []byte, now time.Time) (app.Invitation, error) {
	return run(ctx, "get invitation by token", domain.ErrInvalidToken, func(ctx context.Context, q *sqlcgen.Queries) (app.Invitation, error) {
		r, err := q.GetPendingInvitationByTokenHash(ctx, sqlcgen.GetPendingInvitationByTokenHashParams{TenantID: tenantID, TokenHash: hash, Now: now})
		return app.Invitation{ID: r.ID, TenantID: r.TenantID, Email: r.Email, Role: domain.Role(r.Role), InvitedBy: r.InvitedBy, ExpiresAt: r.ExpiresAt}, err
	})
}

// SetToken stores the hash of the link about to be sent; false if no longer open.
func (Invitations) SetToken(ctx context.Context, tenantID, id uuid.UUID, hash []byte, now time.Time) (bool, error) {
	return run(ctx, "set invitation token", nil, func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.SetInvitationToken(ctx, sqlcgen.SetInvitationTokenParams{TenantID: tenantID, ID: id, TokenHash: hash, Now: now})
		return n == 1, err
	})
}

// Extend sets a new expiry of an open invitation; false if not open.
func (Invitations) Extend(ctx context.Context, tenantID, id uuid.UUID, expiresAt time.Time) (bool, error) {
	return run(ctx, "extend invitation", nil, func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.ExtendInvitation(ctx, sqlcgen.ExtendInvitationParams{TenantID: tenantID, ID: id, ExpiresAt: expiresAt})
		return n == 1, err
	})
}

// Revoke revokes an invitation unless accepted (idempotent).
func (Invitations) Revoke(ctx context.Context, tenantID, id uuid.UUID, now time.Time) (bool, error) {
	return run(ctx, "revoke invitation", nil, func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.RevokeInvitation(ctx, sqlcgen.RevokeInvitationParams{TenantID: tenantID, ID: id, Now: now})
		return n == 1, err
	})
}

// Consume accepts the open, unexpired invitation of hash, or domain.ErrInvalidToken.
func (Invitations) Consume(ctx context.Context, tenantID uuid.UUID, hash []byte, acceptedBy uuid.UUID, now time.Time) (app.Invitation, error) {
	return run(ctx, "consume invitation", domain.ErrInvalidToken, func(ctx context.Context, q *sqlcgen.Queries) (app.Invitation, error) {
		r, err := q.ConsumeInvitation(ctx, sqlcgen.ConsumeInvitationParams{TenantID: tenantID, TokenHash: hash, AcceptedBy: optional(acceptedBy), Now: now})
		return app.Invitation{ID: r.ID, TenantID: tenantID, Email: r.Email, Role: domain.Role(r.Role)}, err
	})
}

// SetAcceptedBy records the user created when accepting as a new account.
func (Invitations) SetAcceptedBy(ctx context.Context, tenantID, id, userID uuid.UUID) error {
	return exec(ctx, "set invitation accepted by", func(ctx context.Context, q *sqlcgen.Queries) error {
		return q.SetInvitationAcceptedBy(ctx, sqlcgen.SetInvitationAcceptedByParams{TenantID: tenantID, ID: id, AcceptedBy: &userID})
	})
}

// ConsumeByEmail accepts the open invitation of email.
func (Invitations) ConsumeByEmail(ctx context.Context, tenantID uuid.UUID, email string, acceptedBy uuid.UUID, now time.Time) (app.Invitation, error) {
	return run(ctx, "consume invitation by email", domain.ErrNotFound, func(ctx context.Context, q *sqlcgen.Queries) (app.Invitation, error) {
		r, err := q.ConsumeInvitationByEmail(ctx, sqlcgen.ConsumeInvitationByEmailParams{TenantID: tenantID, Email: email, AcceptedBy: optional(acceptedBy), Now: now})
		return app.Invitation{ID: r.ID, TenantID: tenantID, Email: email, Role: domain.Role(r.Role)}, err
	})
}

// ---- installation ----

// Installation is the first-admin setup row.
type Installation struct{}

var _ app.Installation = Installation{}

// Done reports whether the setup is complete.
func (Installation) Done(ctx context.Context) (bool, error) {
	return run(ctx, "get installation", nil, func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		at, err := q.GetInstallation(ctx)
		return at != nil, err
	})
}

// CompleteSetup marks the setup done; false if it already was.
func (Installation) CompleteSetup(ctx context.Context, now time.Time) (bool, error) {
	return run(ctx, "complete setup", nil, func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.CompleteSetup(ctx, now)
		return n == 1, err
	})
}

// MarkDone marks the setup done if it was not.
func (Installation) MarkDone(ctx context.Context, now time.Time) error {
	return exec(ctx, "mark setup done", func(ctx context.Context, q *sqlcgen.Queries) error {
		return q.MarkSetupDone(ctx, now)
	})
}
