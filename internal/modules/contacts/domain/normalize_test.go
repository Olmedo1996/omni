package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
)

func TestNormalizeEmail(t *testing.T) {
	long := strings.Repeat("a", 250) + "@b.co" // 255 characters
	tests := []struct {
		in   string
		want string // "" with ok=false means invalid
		ok   bool
	}{
		{"ana@example.com", "ana@example.com", true},
		{"  Ana@Example.COM  ", "ana@example.com", true},
		{"a.b+tag@sub.example.org", "a.b+tag@sub.example.org", true},
		{"", "", true}, // empty means "no email"
		{"   ", "", true},
		{"no-at-sign", "", false},
		{"@example.com", "", false},
		{"ana@", "", false},
		{"ana@nodot", "", false},
		{"a b@example.com", "", false},
		{"Ana <ana@example.com>", "", false}, // a display name is not an address
		{"a@example.com, b@example.com", "", false},
		{"josé@example.com", "", false}, // not ASCII: Go and PostgreSQL would lower-case it differently
		{"İstanbul@example.com", "", false},
		{"ana@exämple.com", "", false},
		{"ana\x00@example.com", "", false},
		{long, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := domain.NormalizeEmail(tt.in)
			if !tt.ok {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestNormalizePhone(t *testing.T) {
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		{"+34600123456", "+34600123456", true},
		{"+34 600 123 456", "+34600123456", true},
		{"+34-600-123-456", "+34600123456", true},
		{" +34 (600) 123.456 ", "+34600123456", true},
		{"+1 415 555 2671", "+14155552671", true},
		{"", "", true}, // empty means "no phone"
		{"   ", "", true},
		{"600123456", "", false},         // no plus: we do not guess the country
		{"0034600123456", "", false},     // international prefix is not E.164
		{"+0600123456", "", false},       // country code cannot start with 0
		{"+3", "", false},                // too short
		{"+1234567890123456", "", false}, // 16 digits
		{"+34 600 12A 456", "", false},
		{"++34600123456", "", false},
		{"+34600123456 ext 5", "", false},
		{"+٣٤600123456", "", false}, // non-ASCII digits
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := domain.NormalizePhone(tt.in)
			if !tt.ok {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestNormalizeName(t *testing.T) {
	_, err := domain.NormalizeName(strings.Repeat("ñ", 201))
	require.Error(t, err, "201 characters is too long (characters, not bytes)")
	got, err := domain.NormalizeName(strings.Repeat("ñ", 200))
	require.NoError(t, err)
	require.Len(t, []rune(got), 200)

	got, err = domain.NormalizeName("  Ana  García ")
	require.NoError(t, err)
	require.Equal(t, "Ana  García", got, "edges are trimmed, inner spaces are kept")

	got, err = domain.NormalizeName("   ")
	require.NoError(t, err)
	require.Empty(t, got, "blank means no name")

	_, err = domain.NormalizeName("Ana\x00")
	require.Error(t, err)
	_, err = domain.NormalizeName("Ana\nGarcía")
	require.Error(t, err)
}

func TestCleanProfileName(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
		ok   bool
	}{
		{"plain", "Ana", "Ana", true},
		{"trimmed", "  Ana  ", "Ana", true},
		{"too long is truncated, not rejected", strings.Repeat("ñ", 300), strings.Repeat("ñ", 200), true},
		{"blank is dropped", "   ", "", false},
		{"empty is dropped", "", "", false},
		{"control characters are dropped", "An\x00a", "", false},
		{"newline is dropped", "Ana\nX", "", false},
		{"emoji kept", "Ana 🌸", "Ana 🌸", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := domain.CleanProfileName(tt.in)
			require.Equal(t, tt.ok, ok)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestValidateExternalID(t *testing.T) {
	require.NoError(t, domain.ValidateExternalID("34600123456"))
	require.NoError(t, domain.ValidateExternalID(strings.Repeat("x", 255)))
	require.ErrorIs(t, domain.ValidateExternalID(""), domain.ErrInvalidExternalID)
	require.ErrorIs(t, domain.ValidateExternalID(strings.Repeat("x", 256)), domain.ErrInvalidExternalID)
	require.ErrorIs(t, domain.ValidateExternalID("a\x00b"), domain.ErrInvalidExternalID)
}

func TestParseSearch(t *testing.T) {
	t.Run("too short", func(t *testing.T) {
		_, err := domain.ParseSearch("a")
		require.Error(t, err)
		_, err = domain.ParseSearch("  a ")
		require.Error(t, err)
	})
	t.Run("empty means no search", func(t *testing.T) {
		s, err := domain.ParseSearch("")
		require.NoError(t, err)
		require.True(t, s.None())
	})
	t.Run("text is lower-cased and escaped for LIKE", func(t *testing.T) {
		s, err := domain.ParseSearch(" 50%_Off\\ ")
		require.NoError(t, err)
		require.Equal(t, `%50\%\_off\\%`, s.Pattern)
		require.Empty(t, s.Digits, "it has letters, so it is not a phone search")
	})
	t.Run("a phone search compares digits only", func(t *testing.T) {
		s, err := domain.ParseSearch("+34 600-12")
		require.NoError(t, err)
		require.Equal(t, "%3460012%", s.Digits)
		require.Equal(t, "%+34 600-12%", s.Pattern)
	})
	t.Run("one digit is not enough for a phone search", func(t *testing.T) {
		s, err := domain.ParseSearch("1a")
		require.NoError(t, err)
		require.Empty(t, s.Digits)
	})
}

func TestNormalizeFields(t *testing.T) {
	f, err := domain.NormalizeFields(" Ana ", "ANA@Example.com", "+34 600 123 456")
	require.NoError(t, err)
	require.Equal(t, "Ana", *f.Name)
	require.Equal(t, "ana@example.com", *f.Email)
	require.Equal(t, "+34600123456", *f.Phone)

	f, err = domain.NormalizeFields("", " ", "")
	require.NoError(t, err)
	require.Nil(t, f.Name)
	require.Nil(t, f.Email)
	require.Nil(t, f.Phone)

	_, err = domain.NormalizeFields("", "nope", "600")
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	require.Equal(t, []domain.FieldError{
		{Field: "email", Code: domain.CodeInvalidEmail},
		{Field: "phone", Code: domain.CodeInvalidPhone},
	}, ve.Fields, "every invalid field is reported at once")
}
