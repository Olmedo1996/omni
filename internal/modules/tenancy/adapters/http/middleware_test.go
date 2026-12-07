package http_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	tenancyhttp "github.com/Olmedo1996/omni/internal/modules/tenancy/adapters/http"
	"github.com/Olmedo1996/omni/internal/modules/tenancy/app"
	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
	"github.com/Olmedo1996/omni/internal/platform/auth"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

var (
	discard = slog.New(slog.NewTextHandler(io.Discard, nil))
	userA   = uuid.MustParse("0190c8a2-0000-7000-8000-0000000000a1")
	acme    = uuid.MustParse("0190c8a2-0000-7000-8000-00000000000a")
)

type fakeResolver struct {
	member bool
	err    error
	calls  int
}

func (f *fakeResolver) ResolveMember(_ context.Context, userID, tenantID uuid.UUID) (app.Member, bool, error) {
	f.calls++
	return app.Member{TenantID: tenantID, UserID: userID, Role: domain.RoleSupervisor}, f.member, f.err
}

type seen struct {
	tenant    uuid.UUID
	member    app.Member
	isMember  bool
	principal auth.Principal
	authErr   error
}

func serve(t *testing.T, r tenancyhttp.MemberResolver, p *auth.Principal) (*httptest.ResponseRecorder, seen) {
	t.Helper()
	return serveWith(t, r, p, "")
}

func serveWith(t *testing.T, r tenancyhttp.MemberResolver, p *auth.Principal, expected string) (*httptest.ResponseRecorder, seen) {
	t.Helper()
	var s seen
	h := tenancyhttp.TenantMiddleware(r, discard)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		s.tenant, _ = ptenancy.TenantID(r.Context())
		s.member, s.isMember = app.MemberFrom(r.Context())
		s.principal, _ = auth.PrincipalFrom(r.Context())
		s.authErr = nil
		if s.isMember {
			_, s.authErr = app.Authorize(r.Context(), domain.PermTenantRead)
		}
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/tenant", nil)
	if expected != "" {
		req.Header.Set(tenancyhttp.ExpectedTenantHeader, expected)
	}
	if p != nil {
		req = req.WithContext(auth.WithPrincipal(req.Context(), *p))
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec, s
}

func TestTenantMiddleware_WithoutActiveCompanyDoesNothing(t *testing.T) {
	r := &fakeResolver{member: true}
	_, s := serve(t, r, nil)
	require.False(t, s.isMember)
	_, s = serve(t, r, &auth.Principal{UserID: userA})
	require.False(t, s.isMember)
	require.Equal(t, uuid.Nil, s.tenant)
	require.Zero(t, r.calls, "no database access")
}

func TestTenantMiddleware_Member(t *testing.T) {
	_, s := serve(t, &fakeResolver{member: true}, &auth.Principal{UserID: userA, ActiveTenantID: acme})
	require.True(t, s.isMember)
	require.Equal(t, app.Member{TenantID: acme, UserID: userA, Role: domain.RoleSupervisor}, s.member)
	require.Equal(t, acme, s.tenant)
}

func TestTenantMiddleware_NoLongerMember(t *testing.T) {
	rec, s := serve(t, &fakeResolver{}, &auth.Principal{UserID: userA, ActiveTenantID: acme})
	require.Equal(t, http.StatusOK, rec.Code)
	require.False(t, s.isMember)
	require.Equal(t, uuid.Nil, s.tenant)
	require.Equal(t, uuid.Nil, s.principal.ActiveTenantID, "the principal drops the company")
	require.Equal(t, userA, s.principal.UserID)
}

func TestTenantMiddleware_DatabaseError(t *testing.T) {
	rec, _ := serve(t, &fakeResolver{err: errors.New("db down")}, &auth.Principal{UserID: userA, ActiveTenantID: acme})
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
}

func TestTenantMiddleware_ExpectedTenantHeader(t *testing.T) {
	p := &auth.Principal{UserID: userA, ActiveTenantID: acme}

	_, s := serveWith(t, &fakeResolver{member: true}, p, acme.String())
	require.NoError(t, s.authErr, "same company as the session")

	_, s = serveWith(t, &fakeResolver{member: true}, p, uuid.NewString())
	require.ErrorIs(t, s.authErr, domain.ErrActiveTenantChanged, "a stale tab")

	_, s = serve(t, &fakeResolver{member: true}, p)
	require.NoError(t, s.authErr, "no header: no check (scripts, the CLI)")

	rec, _ := serveWith(t, &fakeResolver{member: true}, p, "not-a-uuid")
	require.Equal(t, http.StatusBadRequest, rec.Code)
}
