package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/replies/domain"
)

func TestNewSignature(t *testing.T) {
	s, err := domain.NewSignature("  Ana Pérez\r\nSoporte · Acme  ", domain.SignEmail)
	require.NoError(t, err)
	assert.Equal(t, "Ana Pérez\nSoporte · Acme", s.Body)

	s, err = domain.NewSignature("   ", domain.SignNone)
	require.NoError(t, err)
	assert.Empty(t, s.Body, "blank is no signature")

	_, err = domain.NewSignature(strings.Repeat("a", domain.MaxSignatureLen), domain.SignAll)
	require.NoError(t, err)

	for _, c := range []struct {
		body  string
		on    domain.SignDefault
		field string
		code  string
	}{
		{strings.Repeat("a", domain.MaxSignatureLen+1), domain.SignAll, "body", "too_long"},
		{"Ana\x00", domain.SignAll, "body", "invalid"},
		{"Ana", "sometimes", "default_on", "invalid"},
	} {
		_, err := domain.NewSignature(c.body, c.on)
		var ve *domain.ValidationError
		require.True(t, errors.As(err, &ve), c.code)
		assert.Equal(t, []domain.FieldError{{Field: c.field, Code: c.code}}, ve.Fields)
	}
}
