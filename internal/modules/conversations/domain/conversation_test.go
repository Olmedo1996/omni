package domain_test

import (
	"strings"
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
		require.Equal(t, !active || s == domain.StatusSnoozed, domain.CanReopen(s), "a resolved or a snoozed one can be reopened")
	}
	require.False(t, domain.Status("deleted").Valid())
	require.False(t, domain.Status("").Active())
}

func TestNormalizeTags(t *testing.T) {
	got, err := domain.NormalizeTags([]string{"  VIP ", "vip", "", "Facturación"})
	require.NoError(t, err)
	require.Equal(t, []string{"vip", "facturación"}, got)

	_, err = domain.NormalizeTags([]string{strings.Repeat("a", domain.MaxTagLen+1)})
	require.ErrorIs(t, err, domain.ErrInvalidTags)
	_, err = domain.NormalizeTags([]string{"bad\x00tag"})
	require.ErrorIs(t, err, domain.ErrInvalidTags)
	many := make([]string, domain.MaxTags+1)
	for i := range many {
		many[i] = strings.Repeat("x", i+1)
	}
	_, err = domain.NormalizeTags(many)
	require.ErrorIs(t, err, domain.ErrInvalidTags)
	got, err = domain.NormalizeTags(nil)
	require.NoError(t, err)
	require.Empty(t, got)
}

func TestPreview(t *testing.T) {
	require.Equal(t, "hola mundo", domain.Preview("  hola\n\n mundo  "))
	long := domain.Preview(strings.Repeat("ñ", 500))
	require.Equal(t, domain.PreviewLen, len([]rune(long)))
	require.True(t, strings.HasSuffix(long, "…"))
}

func TestPriorityValid(t *testing.T) {
	for _, p := range []domain.Priority{domain.PriorityNone, domain.PriorityLow, domain.PriorityMedium, domain.PriorityHigh, domain.PriorityUrgent} {
		require.True(t, p.Valid())
	}
	require.False(t, domain.Priority("critical").Valid())
	require.False(t, domain.Priority("").Valid())
}
