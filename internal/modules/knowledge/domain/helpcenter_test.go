package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/knowledge/domain"
)

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{
		"¿Hacen envíos a domicilio?":   "hacen-envios-a-domicilio",
		"Año nuevo, ñandú & Cía.":      "ano-nuevo-nandu-cia",
		"  --Ya--  ":                   "ya",
		"日本語":                          "",
		"Precios 2027: plan Pro (USD)": "precios-2027-plan-pro-usd",
	} {
		require.Equal(t, want, domain.Slugify(in, 120), in)
	}
	long := domain.Slugify("uno dos tres cuatro cinco seis siete", 20)
	require.LessOrEqual(t, len(long), 20)
	require.Equal(t, "uno-dos-tres-cuatro", long, "cut at a word")
	require.Equal(t, "envios-2", domain.WithSuffix("envios", 2, 120))
	require.Equal(t, "abcd-12", domain.WithSuffix("abcdefgh", 12, 7))
}

func TestHelpCenter_Normalize(t *testing.T) {
	h, err := domain.HelpCenter{Slug: " Acme-Ayuda ", Name: " Ayuda ", Color: "#0E7490"}.Normalize()
	require.NoError(t, err)
	require.Equal(t, "acme-ayuda", h.Slug)
	require.Equal(t, "Ayuda", h.Name)
	require.Equal(t, "#0e7490", h.Color)
	for slug, code := range map[string]string{"": "required", "ab": "invalid", "a--b": "invalid", "-ab": "invalid", "api": "reserved", "widget": "reserved"} {
		_, err := domain.HelpCenter{Slug: slug, Name: "x"}.Normalize()
		var ve *domain.ValidationError
		require.ErrorAs(t, err, &ve, slug)
		require.Equal(t, domain.FieldError{Field: "slug", Code: code}, ve.Fields[0], slug)
	}
	_, err = domain.HelpCenter{Slug: "acme", Name: "x", Color: "red", WebsiteURL: "javascript:alert(1)"}.Normalize()
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	require.ElementsMatch(t, []domain.FieldError{{Field: "color", Code: "invalid"}, {Field: "website_url", Code: "invalid"}}, ve.Fields)
	require.Equal(t, "acme", domain.DefaultCenterSlug("ACME"))
	require.Equal(t, "ab-ayuda", domain.DefaultCenterSlug("AB"))
	require.Equal(t, "api-ayuda", domain.DefaultCenterSlug("API"))
}

func TestCategory_Normalize(t *testing.T) {
	c, err := domain.Category{Name: " Envíos y entregas "}.Normalize()
	require.NoError(t, err)
	require.Equal(t, "envios-y-entregas", c.Slug)
	_, err = domain.Category{Name: "x", Slug: "Con Espacios"}.Normalize()
	require.Error(t, err)
}

func TestReader_OnePerDayWithoutTheAddress(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	day := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	a := domain.Reader(key, day, "203.0.113.10", "Firefox")
	require.Len(t, a, 16)
	require.Equal(t, a, domain.Reader(key, day.Add(5*time.Hour), "203.0.113.10", "Firefox"), "the same day")
	require.NotEqual(t, a, domain.Reader(key, day.AddDate(0, 0, 1), "203.0.113.10", "Firefox"), "another day")
	require.NotEqual(t, a, domain.Reader(key, day, "203.0.113.11", "Firefox"))
	require.NotEqual(t, a, domain.Reader(key, day, "203.0.113.10", "Safari"))
	require.NotEqual(t, a, domain.Reader([]byte("another key of thirty-two bytes!"), day, "203.0.113.10", "Firefox"))
}

func TestIsBot(t *testing.T) {
	require.True(t, domain.IsBot(""))
	require.True(t, domain.IsBot("Mozilla/5.0 (compatible; Googlebot/2.1)"))
	require.True(t, domain.IsBot("curl/8.5.0"))
	require.True(t, domain.IsBot("facebookexternalhit/1.1"))
	require.False(t, domain.IsBot("Mozilla/5.0 (X11; Linux x86_64) Firefox/140.0"))
}

func TestImageType(t *testing.T) {
	require.Equal(t, "image/png", domain.ImageType([]byte("\x89PNG\r\n\x1a\nrest")))
	require.Equal(t, "image/jpeg", domain.ImageType([]byte{0xff, 0xd8, 0xff, 0xe0}))
	require.Equal(t, "image/webp", domain.ImageType([]byte("RIFF\x00\x00\x00\x00WEBPVP8 ")))
	require.Empty(t, domain.ImageType([]byte("<svg xmlns='http://www.w3.org/2000/svg'/>")))
}

func TestStats_Helpful(t *testing.T) {
	_, ok := domain.Stats{}.Helpful()
	require.False(t, ok)
	p, ok := domain.Stats{Yes: 2, No: 1}.Helpful()
	require.True(t, ok)
	require.Equal(t, 67, p)
}
