package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/tenancy/app"
	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
)

// customRef is the custom role of a membership row (LEFT JOIN): nil when it has none.
func customRef(id *uuid.UUID, name, scope *string, perms []string) *app.CustomRoleRef {
	if id == nil || name == nil {
		return nil
	}
	ref := &app.CustomRoleRef{ID: *id, Name: *name, Extra: permissions(perms)}
	if scope != nil {
		ref.Scope = domain.ConversationScope(*scope)
	}
	return ref
}

func permissions(ps []string) []domain.Permission {
	out := make([]domain.Permission, len(ps))
	for i, p := range ps {
		out[i] = domain.Permission(p)
	}
	return out
}

func strs(ps []domain.Permission) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = string(p)
	}
	return out
}

// nameTaken turns the unique index on the role's name into domain.ErrRoleNameTaken.
func nameTaken(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == "custom_roles_name" {
		return domain.ErrRoleNameTaken
	}
	return err
}

func toCustomRole(r sqlcgen.CustomRole, members int32) app.CustomRole {
	return app.CustomRole{
		ID: r.ID, TenantID: r.TenantID,
		CustomRole: domain.CustomRole{Name: r.Name, Description: r.Description,
			Scope: domain.ConversationScope(r.ConversationScope), Extra: permissions(r.Permissions)},
		Version: r.Version, Members: int(members), CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

// CustomRoles is the custom roles repository (spec 0056).
type CustomRoles struct{}

var _ app.CustomRoles = CustomRoles{}

// Insert creates a role.
func (CustomRoles) Insert(ctx context.Context, r app.CustomRole, now time.Time) (app.CustomRole, error) {
	out, err := run(ctx, "insert custom role", nil, func(ctx context.Context, q *sqlcgen.Queries) (app.CustomRole, error) {
		row, err := q.InsertCustomRole(ctx, sqlcgen.InsertCustomRoleParams{
			ID: r.ID, TenantID: r.TenantID, Name: r.Name, Description: r.Description,
			ConversationScope: string(r.Scope), Permissions: strs(r.Extra), Now: now,
		})
		return toCustomRole(row, 0), nameTaken(err)
	})
	if errors.Is(err, domain.ErrRoleNameTaken) {
		return app.CustomRole{}, domain.ErrRoleNameTaken
	}
	return out, err
}

// List returns the company's roles by name.
func (CustomRoles) List(ctx context.Context, tenantID uuid.UUID) ([]app.CustomRole, error) {
	return run(ctx, "list custom roles", nil, func(ctx context.Context, q *sqlcgen.Queries) ([]app.CustomRole, error) {
		rows, err := q.ListCustomRoles(ctx, tenantID)
		out := make([]app.CustomRole, len(rows))
		for i, r := range rows {
			out[i] = toCustomRole(sqlcgen.CustomRole{ID: r.ID, TenantID: r.TenantID, Name: r.Name, Description: r.Description,
				ConversationScope: r.ConversationScope, Permissions: r.Permissions, Version: r.Version,
				CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}, r.Members)
		}
		return out, err
	})
}

// Get returns one role with its member count.
func (CustomRoles) Get(ctx context.Context, tenantID, id uuid.UUID) (app.CustomRole, error) {
	return run(ctx, "get custom role", domain.ErrNotFound, func(ctx context.Context, q *sqlcgen.Queries) (app.CustomRole, error) {
		r, err := q.GetCustomRole(ctx, sqlcgen.GetCustomRoleParams{TenantID: tenantID, ID: id})
		return toCustomRole(sqlcgen.CustomRole{ID: r.ID, TenantID: r.TenantID, Name: r.Name, Description: r.Description,
			ConversationScope: r.ConversationScope, Permissions: r.Permissions, Version: r.Version,
			CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}, r.Members), err
	})
}

// Lock takes the row lock of a role.
func (CustomRoles) Lock(ctx context.Context, tenantID, id uuid.UUID) (app.CustomRole, error) {
	return run(ctx, "lock custom role", domain.ErrNotFound, func(ctx context.Context, q *sqlcgen.Queries) (app.CustomRole, error) {
		r, err := q.LockCustomRole(ctx, sqlcgen.LockCustomRoleParams{TenantID: tenantID, ID: id})
		return toCustomRole(r, 0), err
	})
}

// Count returns how many roles the company has.
func (CustomRoles) Count(ctx context.Context, tenantID uuid.UUID) (int64, error) {
	return run(ctx, "count custom roles", nil, func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.CountCustomRoles(ctx, tenantID)
	})
}

// Update saves a role at the version read.
func (CustomRoles) Update(ctx context.Context, r app.CustomRole, version int32, now time.Time) (app.CustomRole, error) {
	out, err := run(ctx, "update custom role", domain.ErrVersionConflict, func(ctx context.Context, q *sqlcgen.Queries) (app.CustomRole, error) {
		row, err := q.UpdateCustomRole(ctx, sqlcgen.UpdateCustomRoleParams{
			Name: r.Name, Description: r.Description, ConversationScope: string(r.Scope),
			Permissions: strs(r.Extra), Now: now, TenantID: r.TenantID, ID: r.ID, Version: version,
		})
		return toCustomRole(row, 0), nameTaken(err)
	})
	if errors.Is(err, domain.ErrRoleNameTaken) {
		return app.CustomRole{}, domain.ErrRoleNameTaken
	}
	// The update does not change who has the role.
	out.Members = r.Members
	return out, err
}

// Delete removes a role nobody has (memberships restrict it).
func (CustomRoles) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return exec(ctx, "delete custom role", func(ctx context.Context, q *sqlcgen.Queries) error {
		_, err := q.DeleteCustomRole(ctx, sqlcgen.DeleteCustomRoleParams{TenantID: tenantID, ID: id})
		return err
	})
}

// SetCustomRole gives a member a custom role.
func (Memberships) SetCustomRole(ctx context.Context, tenantID, userID, roleID uuid.UUID, now time.Time) (bool, error) {
	return run(ctx, "set custom role", nil, func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		n, err := q.SetCustomRole(ctx, sqlcgen.SetCustomRoleParams{CustomRoleID: &roleID, Now: now, TenantID: tenantID, UserID: userID})
		return n == 1, err
	})
}

// MoveRoleMembers moves the members of a custom role to another role.
func (Memberships) MoveRoleMembers(ctx context.Context, tenantID, from uuid.UUID, role domain.Role, toCustom *uuid.UUID, now time.Time) (int64, error) {
	return run(ctx, "move role members", nil, func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.MoveRoleMembers(ctx, sqlcgen.MoveRoleMembersParams{Role: string(role), ToCustomRoleID: toCustom, Now: now, TenantID: tenantID, CustomRoleID: &from})
	})
}
