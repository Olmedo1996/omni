package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/teams/domain"
)

func ptr(s string) *string { return &s }

func TestNewFields(t *testing.T) {
	f, err := domain.NewFields("  Billing  ", ptr(" Invoices and refunds "))
	require.NoError(t, err)
	require.Equal(t, domain.Fields{Name: "Billing", Description: "Invoices and refunds"}, f)

	f, err = domain.NewFields("Support", nil)
	require.NoError(t, err)
	require.Empty(t, f.Description)

	for name, code := range map[string]string{
		"   ":                   "required",
		strings.Repeat("a", 61): "too_long",
		"Bad\x00name":           "invalid",
	} {
		_, err := domain.NewFields(name, nil)
		require.Equal(t, &domain.ValidationError{Fields: []domain.FieldError{{Field: "name", Code: code}}}, err, name)
	}
	_, err = domain.NewFields("Ok", ptr(strings.Repeat("d", 201)))
	require.Equal(t, &domain.ValidationError{Fields: []domain.FieldError{{Field: "description", Code: "too_long"}}}, err)
}

func TestNewPatch(t *testing.T) {
	p, err := domain.NewPatch(nil, ptr(""))
	require.NoError(t, err)
	require.Nil(t, p.Name)
	require.Equal(t, "", *p.Description)
	require.False(t, p.Empty())

	p, err = domain.NewPatch(ptr(" Invoices "), nil)
	require.NoError(t, err)
	require.Equal(t, "Invoices", *p.Name)
	require.Nil(t, p.Description)

	p, err = domain.NewPatch(nil, nil)
	require.NoError(t, err)
	require.True(t, p.Empty())

	_, err = domain.NewPatch(ptr(" "), nil)
	require.Error(t, err)
}

func TestCheckMemberCount(t *testing.T) {
	require.NoError(t, domain.CheckMemberCount(1))
	require.NoError(t, domain.CheckMemberCount(50))
	require.Error(t, domain.CheckMemberCount(0))
	require.Error(t, domain.CheckMemberCount(51))
}
