package jobs_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	identityjobs "github.com/Olmedo1996/omni/internal/modules/identity/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/identity/app"
)

func TestEnqueuer_WithoutJobsClientFails(t *testing.T) {
	err := identityjobs.Enqueuer{}.EnqueueEmail(context.Background(), app.EmailVerification, uuid.New(), "es")
	require.ErrorContains(t, err, "no jobs client")
}
