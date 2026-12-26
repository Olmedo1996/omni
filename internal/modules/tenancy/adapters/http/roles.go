package http

import (
	"context"
	"math"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/app"
	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
)

func toCustomRef(c *app.CustomRoleRef) *CustomRoleRef {
	if c == nil {
		return nil
	}
	return &CustomRoleRef{Id: c.ID, Name: c.Name, ConversationScope: ConversationScope(c.Scope)}
}

func effective(r domain.Role, c *app.CustomRoleRef) *[]string {
	var extra []domain.Permission
	if c != nil {
		extra = c.Extra
	}
	ps := domain.EffectivePermissions(r, extra)
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = string(p)
	}
	return &out
}

func toCustomRole(r app.CustomRole) CustomRole {
	perms := make([]GrantablePermission, len(r.Extra))
	for i, p := range r.Extra {
		perms[i] = GrantablePermission(p)
	}
	return CustomRole{Id: r.ID, Name: r.Name, Description: r.Description, ConversationScope: ConversationScope(r.Scope),
		Permissions: perms, Members: r.Members, Version: int(r.Version)}
}

func fromRoleRequest(b CustomRoleRequest) domain.CustomRole {
	r := domain.CustomRole{Name: b.Name}
	if b.Description != nil {
		r.Description = *b.Description
	}
	if b.ConversationScope != nil {
		r.Scope = domain.ConversationScope(*b.ConversationScope)
	}
	r.Extra = make([]domain.Permission, len(b.Permissions))
	for i, p := range b.Permissions {
		r.Extra[i] = domain.Permission(p)
	}
	return r
}

func version32(v int) (int32, error) {
	if v < 1 || v > math.MaxInt32 {
		return 0, domain.ErrVersionConflict
	}
	return int32(v), nil
}

// ListCustomRoles implements GET /api/v1/tenant/roles.
func (s *Server) ListCustomRoles(ctx context.Context, _ ListCustomRolesRequestObject) (ListCustomRolesResponseObject, error) {
	rs, err := s.uc.ListCustomRoles(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListCustomRoles200JSONResponse{Items: make([]CustomRole, len(rs))}
	for i, r := range rs {
		out.Items[i] = toCustomRole(r)
	}
	for _, p := range domain.Grantable() {
		out.Grantable = append(out.Grantable, GrantablePermission(p))
	}
	return out, nil
}

// CreateCustomRole implements POST /api/v1/tenant/roles.
func (s *Server) CreateCustomRole(ctx context.Context, req CreateCustomRoleRequestObject) (CreateCustomRoleResponseObject, error) {
	r, err := s.uc.CreateCustomRole(ctx, fromRoleRequest(*req.Body))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateCustomRole201JSONResponse(toCustomRole(r)), nil
}

// UpdateCustomRole implements PATCH /api/v1/tenant/roles/{role_id}.
func (s *Server) UpdateCustomRole(ctx context.Context, req UpdateCustomRoleRequestObject) (UpdateCustomRoleResponseObject, error) {
	if req.Body.Version == nil {
		return nil, ToHTTP(domain.FieldErr("version", domain.CodeRequired))
	}
	v, err := version32(*req.Body.Version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	r, err := s.uc.UpdateCustomRole(ctx, req.RoleId, v, fromRoleRequest(*req.Body))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateCustomRole200JSONResponse(toCustomRole(r)), nil
}

// DeleteCustomRole implements DELETE /api/v1/tenant/roles/{role_id}.
func (s *Server) DeleteCustomRole(ctx context.Context, req DeleteCustomRoleRequestObject) (DeleteCustomRoleResponseObject, error) {
	v, err := version32(req.Params.Version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	var target app.RoleTarget
	if req.Params.MoveTo != nil {
		if id, err := uuid.Parse(*req.Params.MoveTo); err == nil {
			target.Custom = &id
		} else {
			target.Role = domain.Role(*req.Params.MoveTo)
		}
	}
	if err := s.uc.DeleteCustomRole(ctx, req.RoleId, v, target); err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteCustomRole204Response{}, nil
}
