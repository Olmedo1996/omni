package domain

import (
	"cmp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// MaxTenantNameLen is the maximum length of a company name, in characters.
const MaxTenantNameLen = 100

// Locales of a company (default language of its emails).
const (
	LocaleES = "es"
	LocaleEN = "en"
)

// DefaultTimeZone of a company when none is given.
const DefaultTimeZone = "UTC"

// NormalizeTenantName trims a company name, drops control characters and checks it has
// 1 to 100 characters. Names are not unique.
func NormalizeTenantName(field, raw string) (string, error) {
	n := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(raw, "")))
	switch {
	case n == "":
		return "", FieldErr(field, CodeRequired)
	case utf8.RuneCountInString(n) > MaxTenantNameLen:
		return "", FieldErr(field, CodeTooLong)
	}
	return n, nil
}

// ValidateLocale accepts es and en.
func ValidateLocale(field, l string) error {
	if l != LocaleES && l != LocaleEN {
		return FieldErr(field, CodeInvalidLocale)
	}
	return nil
}

// ValidateTimeZone accepts IANA zone names (Europe/Madrid, UTC), like identity.
func ValidateTimeZone(field, tz string) error {
	if tz == "" || tz == "Local" {
		return FieldErr(field, CodeInvalidTimeZone)
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return FieldErr(field, CodeInvalidTimeZone)
	}
	return nil
}

// Settings are the editable general settings of a company.
type Settings struct {
	Name          string
	DefaultLocale string
	TimeZone      string
}

// SettingsChange is a partial update: nil fields keep their value.
type SettingsChange struct {
	Name          *string
	DefaultLocale *string
	TimeZone      *string
}

// Apply validates ch and returns the settings after it.
func (s Settings) Apply(ch SettingsChange) (Settings, error) {
	var nameErr, localeErr, tzErr error
	if ch.Name != nil {
		s.Name, nameErr = NormalizeTenantName("name", *ch.Name)
	}
	if ch.DefaultLocale != nil {
		s.DefaultLocale, localeErr = *ch.DefaultLocale, ValidateLocale("default_locale", *ch.DefaultLocale)
	}
	if ch.TimeZone != nil {
		s.TimeZone, tzErr = *ch.TimeZone, ValidateTimeZone("time_zone", *ch.TimeZone)
	}
	if err := Collect(nameErr, localeErr, tzErr); err != nil {
		return Settings{}, err
	}
	return s, nil
}

// LocaleFromAcceptLanguage picks es or en from an Accept-Language header, in the order
// the client prefers them; es when none matches (as identity does at sign-up).
func LocaleFromAcceptLanguage(header string) string {
	return cmp.Or(RequestedLocale(header), LocaleES)
}

// RequestedLocale is the first of es or en that an Accept-Language header asks for, or
// empty when it asks for neither, so the caller picks the fallback.
func RequestedLocale(header string) string {
	for part := range strings.SplitSeq(header, ",") {
		tag := strings.ToLower(strings.TrimSpace(strings.SplitN(part, ";", 2)[0]))
		if lang := strings.SplitN(tag, "-", 2)[0]; lang == LocaleES || lang == LocaleEN {
			return lang
		}
	}
	return ""
}
