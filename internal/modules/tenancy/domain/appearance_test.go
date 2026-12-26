package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
)

func TestNormalizeAppearance(t *testing.T) {
	c := " #6E62CD "
	a, err := domain.NormalizeAppearance(domain.Appearance{PrimaryColor: &c, Radius: domain.RadiusRound, FontSize: domain.FontLarge})
	require.NoError(t, err)
	require.Equal(t, "#6e62cd", *a.PrimaryColor)

	empty := ""
	a, err = domain.NormalizeAppearance(domain.Appearance{PrimaryColor: &empty, Radius: domain.RadiusMedium, FontSize: domain.FontNormal})
	require.NoError(t, err)
	require.Nil(t, a.PrimaryColor, "an empty colour is Omni's own")

	bad := "red"
	_, err = domain.NormalizeAppearance(domain.Appearance{PrimaryColor: &bad, Radius: "huge", FontSize: "tiny"})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	require.Equal(t, []domain.FieldError{
		{Field: "primary_color", Code: domain.CodeInvalidColor},
		{Field: "radius", Code: domain.CodeInvalidRadius},
		{Field: "font_size", Code: domain.CodeInvalidFontSize},
	}, ve.Fields)
}

func TestImageType(t *testing.T) {
	require.Equal(t, "image/png", domain.ImageType([]byte("\x89PNG\r\n\x1a\n....")))
	require.Equal(t, "image/jpeg", domain.ImageType([]byte{0xff, 0xd8, 0xff, 0xe0}))
	require.Equal(t, "image/webp", domain.ImageType([]byte("RIFF\x00\x00\x00\x00WEBPVP8 ")))
	require.Empty(t, domain.ImageType([]byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`)))
	require.True(t, domain.IsImageKind(domain.ImageFavicon))
	require.False(t, domain.IsImageKind("banner"))
}
