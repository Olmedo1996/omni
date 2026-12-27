package domain

import (
	"regexp"
	"strings"
)

// Appearance is the look a company gives Omni for its people (spec 0057 §5). A nil colour is
// Omni's own: the panel generates every other colour from this one, so no CSS is stored.
type Appearance struct {
	PrimaryColor *string
	Radius       string
	FontSize     string
}

// The radius and size steps a company picks from.
const (
	RadiusSquare = "square"
	RadiusSoft   = "soft"
	RadiusMedium = "medium"
	RadiusRound  = "round"

	FontSmall  = "small"
	FontNormal = "normal"
	FontLarge  = "large"
)

// Codes of the appearance fields.
const (
	CodeInvalidColor    = "invalid_color"
	CodeInvalidRadius   = "invalid_radius"
	CodeInvalidFontSize = "invalid_font_size"
)

// DefaultAppearance is Omni's own look.
func DefaultAppearance() Appearance {
	return Appearance{Radius: RadiusMedium, FontSize: FontNormal}
}

var hexColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// NormalizeAppearance lower-cases the colour, turns an empty one into Omni's and checks each
// value is one of its steps.
func NormalizeAppearance(a Appearance) (Appearance, error) {
	var colorErr, radiusErr, sizeErr error
	if a.PrimaryColor != nil {
		c := strings.ToLower(strings.TrimSpace(*a.PrimaryColor))
		switch {
		case c == "":
			a.PrimaryColor = nil
		case !hexColor.MatchString(c):
			colorErr = FieldErr("primary_color", CodeInvalidColor)
		default:
			a.PrimaryColor = &c
		}
	}
	switch a.Radius {
	case RadiusSquare, RadiusSoft, RadiusMedium, RadiusRound:
	default:
		radiusErr = FieldErr("radius", CodeInvalidRadius)
	}
	switch a.FontSize {
	case FontSmall, FontNormal, FontLarge:
	default:
		sizeErr = FieldErr("font_size", CodeInvalidFontSize)
	}
	if err := Collect(colorErr, radiusErr, sizeErr); err != nil {
		return Appearance{}, err
	}
	return a, nil
}

// The images of a company's look (spec 0057 part 3).
const (
	ImageLogoLight = "logo_light"
	ImageLogoDark  = "logo_dark"
	ImageFavicon   = "favicon"

	// MaxImageBytes is the largest image, as the help center's logo.
	MaxImageBytes = 512 << 10

	CodeNotImage = "not_image"
)

// IsImageKind reports whether k names one of the images.
func IsImageKind(k string) bool {
	return k == ImageLogoLight || k == ImageLogoDark || k == ImageFavicon
}

// ImageType is the type of a PNG, JPEG or WebP image by its first bytes; empty for anything
// else, SVG included, which can carry scripts.
func ImageType(b []byte) string {
	switch {
	case len(b) >= 8 && string(b[:8]) == "\x89PNG\r\n\x1a\n":
		return "image/png"
	case len(b) >= 3 && b[0] == 0xff && b[1] == 0xd8 && b[2] == 0xff:
		return "image/jpeg"
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "image/webp"
	}
	return ""
}
