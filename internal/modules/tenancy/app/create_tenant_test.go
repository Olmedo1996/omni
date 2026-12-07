package app_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/app"
	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
)

func TestCreateTenant_Rejections(t *testing.T) {
	verified, unverified := uuid.New(), uuid.New()
	ident := fakeIdentity{users: map[uuid.UUID]app.User{
		verified: {ID: verified, EmailVerified: true, Locale: "es", TimeZone: "UTC"}, unverified: {ID: unverified},
	}}
	in := app.CreateTenantInput{Name: "Acme"}

	svc, ftx := newService(func(d *app.Deps) { d.TenantCreationEnabled = false; d.Identity = ident })
	_, err := svc.CreateTenant(context.Background(), app.Actor{UserID: verified}, in)
	require.ErrorIs(t, err, domain.ErrTenantCreationDisabled)
	require.Zero(t, ftx.opened, "checked before the database")

	svc, _ = newService(func(d *app.Deps) { d.Identity = ident })
	_, err = svc.CreateTenant(context.Background(), app.Actor{UserID: unverified}, in)
	require.ErrorIs(t, err, domain.ErrEmailNotVerified)

	svc, _ = newService(func(d *app.Deps) { d.Identity = ident; d.Limiter = fakeLimiter{reject: true} })
	_, err = svc.CreateTenant(context.Background(), app.Actor{UserID: verified}, in)
	var rl *domain.RateLimitedError
	require.ErrorAs(t, err, &rl)
}
