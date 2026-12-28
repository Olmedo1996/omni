package domain_test

import (
	"bytes"
	"crypto/rand"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/webchat/domain"
)

func TestNormalizeDomains(t *testing.T) {
	got, err := domain.NormalizeDomains([]string{" Shop.Example.com ", "*.example.com", "shop.example.com", "localhost"})
	require.NoError(t, err)
	require.Equal(t, []string{"shop.example.com", "*.example.com", "localhost"}, got)
	for _, bad := range []string{"https://example.com", "example.com/path", "ex*ample.com", "*", "com", "example.com:443", "a..b"} {
		_, err := domain.NormalizeDomains([]string{bad})
		require.Error(t, err, bad)
	}
}

func TestAllowedOrigin(t *testing.T) {
	ds := []string{"shop.example.com", "*.acme.io"}
	require.True(t, domain.AllowedOrigin(ds, "https://shop.example.com"))
	require.True(t, domain.AllowedOrigin(ds, "http://shop.example.com:8080"))
	require.True(t, domain.AllowedOrigin(ds, "https://a.acme.io"))
	require.False(t, domain.AllowedOrigin(ds, "https://acme.io"))
	require.False(t, domain.AllowedOrigin(ds, "https://evilacme.io"))
	require.False(t, domain.AllowedOrigin(ds, "https://shop.example.com.evil.com"))
	require.False(t, domain.AllowedOrigin(ds, "null"))
	require.False(t, domain.AllowedOrigin(nil, "file://x"))
	require.True(t, domain.AllowedOrigin(nil, "https://any.site"))
}

func TestSecretsVerify(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	s := domain.Secrets{Current: "new", Previous: "old", PreviousUntil: now.Add(time.Hour)}
	require.True(t, s.Verify("user-1", domain.Sign("new", "user-1"), now))
	require.True(t, s.Verify("user-1", domain.Sign("old", "user-1"), now))
	require.False(t, s.Verify("user-1", domain.Sign("old", "user-1"), now.Add(2*time.Hour)))
	require.False(t, s.Verify("user-2", domain.Sign("new", "user-1"), now))
	require.False(t, s.Verify("user-1", "zz", now))
	require.False(t, domain.Secrets{}.Verify("user-1", domain.Sign("", "user-1"), now))
}

func TestVisitorToken(t *testing.T) {
	tenant := uuid.New()
	raw, tok, err := domain.NewVisitorToken(rand.Reader, tenant)
	require.NoError(t, err)
	require.Len(t, raw, 64)
	got, err := domain.ParseVisitorToken(raw)
	require.NoError(t, err)
	require.Equal(t, tenant, got.Tenant)
	require.True(t, bytes.Equal(tok.Hash, got.Hash))
	_, err = domain.ParseVisitorToken(raw[:63] + "!")
	require.Error(t, err)
	_, err = domain.ParseVisitorToken("short")
	require.Error(t, err)
}

func TestSettingsNormalize(t *testing.T) {
	s := domain.DefaultSettings()
	s.Color = " #1F93FF "
	got, err := s.Normalize()
	require.NoError(t, err)
	require.Equal(t, "#1f93ff", got.Color)
	s.Color, s.ReplyTime, s.PrechatPhone = "red", "soon", "maybe"
	_, err = s.Normalize()
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	require.Len(t, ve.Fields, 3)
}

func TestFrameAncestors(t *testing.T) {
	if got := domain.FrameAncestors(nil); got != "https: http:" {
		t.Fatalf("empty list: %q", got)
	}
	got := domain.FrameAncestors([]string{"shop.example.com", "*.example.org"})
	want := "https://shop.example.com:* http://shop.example.com:* https://*.example.org:* http://*.example.org:*"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSecretsVerifyClaims(t *testing.T) {
	now := time.Now()
	s := domain.Secrets{Current: "new"}
	hash := domain.Sign("new", domain.ClaimsMessage("user-1", "ana@example.com", "+5491122334455"))
	require.True(t, s.VerifyClaims("user-1", "ana@example.com", "+5491122334455", hash, now))
	require.False(t, s.VerifyClaims("user-1", "otra@example.com", "+5491122334455", hash, now), "another email")
	require.False(t, s.VerifyClaims("user-1", "ana@example.com", "", hash, now), "phone left out")
	require.False(t, s.Verify("user-1", hash, now), "the claims hash does not sign the identifier alone")
}
