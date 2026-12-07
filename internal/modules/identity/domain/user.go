// Package domain holds the identity entities and rules. No infrastructure imports.
package domain

import (
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// MaxEmailLen is the maximum length of an email address (RFC 5321 path limit).
const MaxEmailLen = 254

// MaxDisplayNameLen is the maximum length of a display name, in characters.
const MaxDisplayNameLen = 100

// Locales of the emails and, later, of the interface (spec 0006).
const (
	LocaleES = "es"
	LocaleEN = "en"
)

// DefaultTimeZone is used when the browser sends none or an invalid one.
const DefaultTimeZone = "UTC"

// User is a global person account. It belongs to no tenant: tenant access comes
// from memberships (spec 0004).
type User struct {
	ID            uuid.UUID
	Email         string
	DisplayName   string
	Locale        string
	TimeZone      string
	EmailVerified bool
}

// NormalizeEmail trims and lower-cases an email and checks its format. The database
// compares emails case-insensitively (citext); lower case here keeps rate limit keys and
// stored values consistent.
func NormalizeEmail(raw string) (string, error) {
	e := strings.ToLower(strings.TrimSpace(raw))
	if e == "" {
		return "", fieldErr("email", CodeRequired)
	}
	if len(e) > MaxEmailLen {
		return "", fieldErr("email", CodeTooLong)
	}
	a, err := mail.ParseAddress(e)
	if err != nil || a.Address != e || !strings.Contains(e[strings.LastIndexByte(e, '@')+1:], ".") {
		return "", fieldErr("email", CodeInvalidEmail)
	}
	return e, nil
}

// NormalizeDisplayName trims a display name and checks it is present and not too long.
func NormalizeDisplayName(raw string) (string, error) {
	// Control characters (NUL included) never belong in a name shown to people.
	n := strings.TrimSpace(StripControl(strings.ToValidUTF8(raw, "")))
	switch {
	case n == "":
		return "", fieldErr("display_name", CodeRequired)
	case utf8.RuneCountInString(n) > MaxDisplayNameLen:
		return "", fieldErr("display_name", CodeTooLong)
	}
	return n, nil
}

// ValidateLocale accepts es and en.
func ValidateLocale(l string) error {
	if l != LocaleES && l != LocaleEN {
		return fieldErr("locale", CodeInvalidLocale)
	}
	return nil
}

// ValidateTimeZone accepts IANA zone names (Europe/Madrid, UTC). "Local" and "" are
// not names of a zone.
func ValidateTimeZone(tz string) error {
	if tz == "" || tz == "Local" {
		return fieldErr("time_zone", CodeInvalidTimeZone)
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return fieldErr("time_zone", CodeInvalidTimeZone)
	}
	return nil
}

// TimeZoneOrDefault returns tz if valid, else UTC (sign-up: the browser's zone is a hint).
func TimeZoneOrDefault(tz string) string {
	if ValidateTimeZone(tz) != nil {
		return DefaultTimeZone
	}
	return tz
}

// LocaleFromAcceptLanguage picks es or en from an Accept-Language header, in the order
// the client prefers them; es when none matches.
func LocaleFromAcceptLanguage(header string) string {
	for part := range strings.SplitSeq(header, ",") {
		tag := strings.ToLower(strings.TrimSpace(strings.SplitN(part, ";", 2)[0]))
		lang := strings.SplitN(tag, "-", 2)[0]
		if lang == LocaleES || lang == LocaleEN {
			return lang
		}
	}
	return LocaleES
}
