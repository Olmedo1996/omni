package http

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/app"
	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// ExpectedTenantHeader carries the company a browser tab believes is active. When present,
// tenancy.Authorize answers 409 active_tenant_changed if it is not the session's active
// company (spec 0004 §4). It is only compared, never used to choose the company.
const ExpectedTenantHeader = "X-Omni-Tenant"

// MemberResolver checks that the user is still a member of the session's company
// (*app.Service).
type MemberResolver interface {
	ResolveMember(ctx context.Context, userID, tenantID uuid.UUID) (app.Member, bool, error)
}

// TenantMiddleware puts the active company and the role in the context of every request
// whose session has an active company the user is still a member of (spec 0004 §4). It
// runs after authentication and CSRF. Without a session or an active company the request
// goes on without a company (the handlers that need one answer 403 no_active_tenant).
// When the membership is gone the request goes on without a company and with a
// Principal whose ActiveTenantID is cleared. A database error is a 503. A malformed
// ExpectedTenantHeader is a 400.
func TenantMiddleware(r MemberResolver, logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if v := req.Header.Get(ExpectedTenantHeader); v != "" {
				want, err := uuid.Parse(v)
				if err != nil {
					httpx.WriteError(w, req, logger, httpx.BadRequest("Invalid "+ExpectedTenantHeader+" header."))
					return
				}
				req = req.WithContext(app.WithExpectedTenant(req.Context(), want))
			}
			p, ok := auth.PrincipalFrom(req.Context())
			if !ok || p.ActiveTenantID == uuid.Nil {
				next.ServeHTTP(w, req)
				return
			}
			if p.IsAPIKey() {
				// Spec 0043: the apikeys authenticator checked the key in its company; the key
				// has no membership and sees the company like an administrator, capped by
				// domain.APIKeyMay in Authorize.
				m := app.Member{TenantID: p.ActiveTenantID, UserID: p.UserID, Role: domain.RoleAdmin, APIKey: true, ReadOnly: p.APIKeyReadOnly}
				next.ServeHTTP(w, req.WithContext(app.WithMember(req.Context(), m)))
				return
			}
			m, member, err := r.ResolveMember(req.Context(), p.UserID, p.ActiveTenantID)
			if err != nil {
				httpx.WriteError(w, req, logger, httpx.ServiceUnavailable(err))
				return
			}
			ctx := req.Context()
			if !member {
				p.ActiveTenantID = uuid.Nil
				ctx = auth.WithPrincipal(ctx, p)
			} else {
				ctx = app.WithMember(ctx, m)
				trace.SpanFromContext(ctx).SetAttributes(
					attribute.String("omni.tenant_id", m.TenantID.String()), attribute.String("omni.role", string(m.Role)))
			}
			next.ServeHTTP(w, req.WithContext(ctx))
		})
	}
}
