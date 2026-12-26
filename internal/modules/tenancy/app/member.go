package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
	"github.com/Olmedo1996/omni/internal/platform/auth"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Member is the membership the tenancy middleware validated for a request: the active
// company and the role of the user in it.
type Member struct {
	TenantID uuid.UUID
	UserID   uuid.UUID
	Role     domain.Role
	// APIKey marks a request made with a company API key (spec 0043): it sees the company
	// like an administrator but may only use the permissions domain.APIKeyMay allows.
	APIKey   bool
	ReadOnly bool
	// Custom is the member's custom role (spec 0056): Role is then agent, and Can adds
	// the role's extra permissions.
	Custom *CustomRoleRef
}

// Can reports whether the member's role, with its custom role, has p. Every module asks
// this, never Role.Can, so a custom role counts everywhere (spec 0056).
func (m Member) Can(p domain.Permission) bool { return domain.CanWith(m.Role, m.Custom.extra(), p) }

// ConversationScope is which conversations of their inboxes the member sees (spec 0056 §5):
// all of them unless their custom role narrows it.
func (m Member) ConversationScope() domain.ConversationScope {
	if m.Custom == nil || m.Custom.Scope == "" {
		return domain.ScopeAll
	}
	return m.Custom.Scope
}

type memberKey struct{}

// WithMember returns ctx with the validated membership and its company
// (ptenancy.WithTenantID). Only the middleware calls it, after reading the membership.
func WithMember(ctx context.Context, m Member) context.Context {
	return context.WithValue(ptenancy.WithTenantID(ctx, m.TenantID), memberKey{}, m)
}

// MemberFrom returns the validated membership of the request, if any.
func MemberFrom(ctx context.Context) (Member, bool) {
	m, ok := ctx.Value(memberKey{}).(Member)
	return m, ok
}

type deniedKey struct{}

// WithAccessDenied returns ctx in which every action on the active company fails with
// err: the sso module uses it when the company signs its people in only through its
// own provider and this session was not (spec 0022). Requests that do not act on the
// company (who am I, my companies, switch, log out) still work.
func WithAccessDenied(ctx context.Context, err error) context.Context {
	return context.WithValue(ctx, deniedKey{}, err)
}

type expectedKey struct{}

// WithExpectedTenant returns ctx with the company the client believes is active (the
// X-Omni-Tenant header). It never chooses the company: Authorize only compares it with
// the session's.
func WithExpectedTenant(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, expectedKey{}, id)
}

// Authorize returns the membership of the request if its role has p: without a session
// domain.ErrUnauthenticated; without an active company domain.ErrNoActiveTenant; when the client expected another company (a tab left
// on the previous one) domain.ErrActiveTenantChanged; without the permission
// domain.ErrForbidden.
func Authorize(ctx context.Context, p domain.Permission) (Member, error) {
	m, err := ActiveMember(ctx)
	if err != nil {
		return Member{}, err
	}
	if !m.Can(p) {
		return Member{}, domain.ErrForbidden
	}
	if m.APIKey && !domain.APIKeyMay(p, m.ReadOnly) {
		return Member{}, domain.ErrForbidden
	}
	return m, nil
}

// ActiveMember is Authorize without a permission, for actions every role may take on the
// active company (leaving it).
func ActiveMember(ctx context.Context) (Member, error) {
	m, ok := MemberFrom(ctx)
	if !ok {
		if _, signedIn := auth.PrincipalFrom(ctx); !signedIn {
			return Member{}, domain.ErrUnauthenticated
		}
		return Member{}, domain.ErrNoActiveTenant
	}
	if want, set := ctx.Value(expectedKey{}).(uuid.UUID); set && want != m.TenantID {
		return Member{}, domain.ErrActiveTenantChanged
	}
	if denied, _ := ctx.Value(deniedKey{}).(error); denied != nil {
		return Member{}, denied
	}
	return m, nil
}

// ResolveMember checks, in a transaction of the session's active company, that the user
// is still a member (spec 0004 §4 "Petición con empresa"). ok=false when not: the
// company is then cleared from the user's sessions (best effort: without a membership
// there is no access anyway).
func (s *Service) ResolveMember(ctx context.Context, userID, tenantID uuid.UUID) (Member, bool, error) {
	var m Membership
	err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, tenantID), func(ctx context.Context) error {
		var err error
		m, err = s.d.Memberships.Get(ctx, tenantID, userID)
		return err
	})
	switch {
	case errors.Is(err, domain.ErrNotFound):
		cerr := s.d.Tx.WithoutTenant(ctx, "tenancy.clear_stale_active_tenant", func(ctx context.Context) error {
			return s.d.Identity.ClearActiveTenantTx(ctx, userID, tenantID)
		})
		if cerr != nil {
			s.d.Logger.WarnContext(ctx, "clear stale active tenant failed", "err", cerr.Error())
		}
		return Member{}, false, nil
	case err != nil:
		return Member{}, false, err
	}
	return Member{TenantID: tenantID, UserID: userID, Role: m.Role, Custom: m.Custom}, true, nil
}

// recheck reads the actor's membership again inside the use case transaction: the role the
// middleware read is from another transaction, and an admin demoted or removed while this
// request was in flight must not act as admin (reviewer finding of spec 0004).
func (s *Service) recheck(ctx context.Context, m Member, p domain.Permission) error {
	me, err := s.d.Memberships.Get(ctx, m.TenantID, m.UserID)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return domain.ErrNoActiveTenant
	case err != nil:
		return err
	case !me.Can(p):
		return domain.ErrForbidden
	}
	return nil
}
