package app_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/app"
	"github.com/Olmedo1996/omni/internal/platform/id"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// The job runs only in the company of its metadata: a job whose args name another
// company (or none) is refused before opening a transaction.
func TestSendInvitation_TenantMismatchOpensNoTransaction(t *testing.T) {
	svc, ftx := newService(func(*app.Deps) {})
	tid, inv := id.New(), id.New()

	err := svc.SendInvitation(context.Background(), tid, inv)
	require.ErrorIs(t, err, app.ErrJobTenantMismatch)

	err = svc.SendInvitation(ptenancy.WithTenantID(context.Background(), id.New()), tid, inv)
	require.ErrorIs(t, err, app.ErrJobTenantMismatch)
	require.Zero(t, ftx.opened)
}
