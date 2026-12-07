package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

func code(t *testing.T, err error) string {
	t.Helper()
	var ve *domain.ValidationError
	require.True(t, errors.As(err, &ve), "want a validation error, got %v", err)
	require.Len(t, ve.Fields, 1)
	return ve.Fields[0].Code
}

func TestValidatePassword(t *testing.T) {
	require.NoError(t, domain.ValidatePassword("password", "correct horse battery", "ana@example.com"))
	require.NoError(t, domain.ValidatePassword("password", strings.Repeat("ñ", 10), ""), "counts characters, not bytes")
	require.Equal(t, domain.CodePasswordTooShort, code(t, domain.ValidatePassword("password", strings.Repeat("ñ", 9), "")))
	require.Equal(t, domain.CodePasswordTooLong, code(t, domain.ValidatePassword("password", strings.Repeat("a", 129), "")))
	require.NoError(t, domain.ValidatePassword("password", strings.Repeat("ab", 64), ""), "128 is allowed")
	require.Equal(t, domain.CodePasswordTooCommon, code(t, domain.ValidatePassword("password", "1234567890", "")))
	require.Equal(t, domain.CodePasswordTooCommon, code(t, domain.ValidatePassword("password", "QWERTYUIOP", "")), "ignores case")
	require.Equal(t, domain.CodePasswordEqualsEmail, code(t, domain.ValidatePassword("password", "Ana@Example.com", "ana@example.com")))

	var ve *domain.ValidationError
	require.ErrorAs(t, domain.ValidatePassword("new_password", "short", ""), &ve)
	require.Equal(t, "new_password", ve.Fields[0].Field)
}

func TestNormalizeEmail(t *testing.T) {
	e, err := domain.NormalizeEmail("  Ana@Example.COM ")
	require.NoError(t, err)
	require.Equal(t, "ana@example.com", e)
	for raw, want := range map[string]string{
		"":                      domain.CodeRequired,
		"ana":                   domain.CodeInvalidEmail,
		"Ana <ana@example.com>": domain.CodeInvalidEmail,
		"ana@localhost":         domain.CodeInvalidEmail,
		strings.Repeat("a", 250) + "@example.com": domain.CodeTooLong,
	} {
		_, err := domain.NormalizeEmail(raw)
		require.Equal(t, want, code(t, err), raw)
	}
}

func TestNormalizeDisplayName(t *testing.T) {
	n, err := domain.NormalizeDisplayName("  Ana  ")
	require.NoError(t, err)
	require.Equal(t, "Ana", n)
	_, err = domain.NormalizeDisplayName("   ")
	require.Equal(t, domain.CodeRequired, code(t, err))
	_, err = domain.NormalizeDisplayName(strings.Repeat("ñ", 101))
	require.Equal(t, domain.CodeTooLong, code(t, err))
	n, err = domain.NormalizeDisplayName("A\x00n\x1ba\xff")
	require.NoError(t, err)
	require.Equal(t, "Ana", n, "no control characters or invalid UTF-8 (PostgreSQL rejects NUL)")
	_, err = domain.NormalizeDisplayName("\x00\x00")
	require.Equal(t, domain.CodeRequired, code(t, err))
}

func TestLocaleAndTimeZone(t *testing.T) {
	require.NoError(t, domain.ValidateLocale("es"))
	require.NoError(t, domain.ValidateLocale("en"))
	require.Equal(t, domain.CodeInvalidLocale, code(t, domain.ValidateLocale("fr")))
	require.NoError(t, domain.ValidateTimeZone("Europe/Madrid"))
	require.NoError(t, domain.ValidateTimeZone("UTC"))
	for _, tz := range []string{"", "Local", "Mars/Olympus", "../etc/passwd"} {
		require.Equal(t, domain.CodeInvalidTimeZone, code(t, domain.ValidateTimeZone(tz)), tz)
	}
	require.Equal(t, "UTC", domain.TimeZoneOrDefault("nope"))
	require.Equal(t, "America/Asuncion", domain.TimeZoneOrDefault("America/Asuncion"))
}

func TestLocaleFromAcceptLanguage(t *testing.T) {
	for h, want := range map[string]string{
		"":                        "es",
		"en-US,en;q=0.9":          "en",
		"fr-FR, en;q=0.8":         "en",
		"es-PY,es;q=0.9,en;q=0.8": "es",
		"de":                      "es",
	} {
		require.Equal(t, want, domain.LocaleFromAcceptLanguage(h), h)
	}
}

func TestCollect(t *testing.T) {
	require.NoError(t, domain.Collect(nil, nil))
	err := domain.Collect(domain.FieldErr("email", "required"), nil, domain.FieldErr("password", "password_too_short"))
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	require.Len(t, ve.Fields, 2)
	other := errors.New("boom")
	require.ErrorIs(t, domain.Collect(domain.FieldErr("email", "required"), other), other)
}

func TestSessionAndTokenTimes(t *testing.T) {
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	idle, created := domain.ActiveSince(now)
	require.Equal(t, now.Add(-7*24*time.Hour), idle)
	require.Equal(t, now.Add(-30*24*time.Hour), created)
	require.Equal(t, 24*time.Hour, domain.PurposeEmailVerification.TTL())
	require.Equal(t, time.Hour, domain.PurposePasswordReset.TTL())
	require.Len(t, []rune(domain.CutUserAgent(strings.Repeat("ñ", 300))), 256)
	require.Equal(t, "Firefox", domain.CutUserAgent("Firefox"))
	require.Equal(t, "Firefox", domain.CutUserAgent("Fire\x00fox\xfe\n"))
}
