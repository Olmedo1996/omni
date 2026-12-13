package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

func TestStatusRules(t *testing.T) {
	for s, active := range map[domain.Status]bool{
		domain.StatusOpen: true, domain.StatusPending: true, domain.StatusSnoozed: true, domain.StatusResolved: false,
	} {
		require.Equal(t, active, s.Active(), s)
		require.True(t, s.Valid())
		require.Equal(t, active, domain.CanResolve(s), "only active ones can be resolved")
		require.Equal(t, !active, domain.CanReopen(s), "only a resolved one can be reopened")
	}
	require.False(t, domain.Status("deleted").Valid())
	require.False(t, domain.Status("").Active())
}
