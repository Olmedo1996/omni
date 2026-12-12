package domain

import (
	"net/mail"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limits of spec 0007 §5.
const (
	maxEmailLen      = 254
	maxNameRunes     = 200
	maxExternalIDLen = 255
	minSearchRunes   = 2
	minPhoneDigits   = 2
	maxPhoneDigits   = 15
)

// Fields are the three data of a contact, already normalised. nil means "none".
type Fields struct {
	Name, Email, Phone *string
}

// NormalizeFields normalises the three fields of a request (an empty string means
// "none") and returns every invalid one at once.
func NormalizeFields(name, email, phone string) (Fields, error) {
	n, errN := NormalizeName(name)
	e, errE := NormalizeEmail(email)
	p, errP := NormalizePhone(phone)
	if err := validation(errN, errE, errP); err != nil {
		return Fields{}, err
	}
	return Fields{Name: optional(n), Email: optional(e), Phone: optional(p)}, nil
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// NormalizeEmail trims the address and lower-cases it. Empty means "no email". Only
// printable ASCII is accepted: Go and PostgreSQL then lower-case it the same way (the
// CHECK of the table needs it) and the unique index is reliable. Anything that is not a
// single plain address ("Ana <a@b.com>", lists) is rejected.
func NormalizeEmail(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	bad := FieldError{Field: "email", Code: CodeInvalidEmail}
	if len(s) > maxEmailLen {
		return "", bad
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '!' || s[i] > '~' {
			return "", bad
		}
	}
	s = strings.ToLower(s)
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s {
		return "", bad
	}
	at := strings.LastIndexByte(s, '@')
	local, host := s[:at], s[at+1:]
	if local == "" || !strings.Contains(host, ".") || strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") {
		return "", bad
	}
	return s, nil
}

// NormalizePhone removes spaces, hyphens, dots and parentheses and requires E.164: a
// plus, a country code that does not start with 0 and 2 to 15 digits in total. Empty
// means "no phone". It does not guess the country: without the plus it is invalid.
func NormalizePhone(raw string) (string, error) {
	s := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '-', '.', '(', ')':
			return -1
		}
		return r
	}, strings.TrimSpace(raw))
	if s == "" {
		return "", nil
	}
	bad := FieldError{Field: "phone", Code: CodeInvalidPhone}
	digits := len(s) - 1
	if s[0] != '+' || digits < minPhoneDigits || digits > maxPhoneDigits || s[1] == '0' {
		return "", bad
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return "", bad
		}
	}
	return s, nil
}

// NormalizeName trims the name. Empty means "no name". Over 200 characters or with
// control characters (line breaks included) is invalid.
func NormalizeName(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if hasControl(s) {
		return "", FieldError{Field: "name", Code: CodeInvalidCharacters}
	}
	if utf8.RuneCountInString(s) > maxNameRunes {
		return "", FieldError{Field: "name", Code: CodeTooLong}
	}
	return s, nil
}

// CleanProfileName prepares the profile name a provider sends. It never fails the
// ingestion: a name with control characters or blank is dropped, a long one is
// truncated to 200 characters.
func CleanProfileName(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || hasControl(s) {
		return "", false
	}
	if utf8.RuneCountInString(s) > maxNameRunes {
		s = strings.TrimSpace(string([]rune(s)[:maxNameRunes]))
	}
	return s, s != ""
}

// ValidateExternalID checks the id of an identity in its connection: 1 to 255
// characters, no control characters. The adapter of the channel normalises it before.
func ValidateExternalID(s string) error {
	n := utf8.RuneCountInString(s)
	if n < 1 || n > maxExternalIDLen || hasControl(s) {
		return ErrInvalidExternalID
	}
	return nil
}

func hasControl(s string) bool {
	return strings.IndexFunc(s, unicode.IsControl) >= 0
}

// Search is the search text of the contact list, ready to bind as LIKE patterns.
type Search struct {
	// Pattern is the lower-case text escaped for LIKE (backslash is the escape
	// character) between %: it is looked up in name and email.
	Pattern string
	// Digits is set when the text looks like part of a phone number: only the digits
	// between %, looked up in the phone.
	Digits string
}

// None reports whether there is no search.
func (s Search) None() bool { return s.Pattern == "" }

// ParseSearch prepares the "q" parameter: empty is no search; a single character is
// too short: a search of one character matches almost everybody.
func ParseSearch(q string) (Search, error) {
	s := strings.TrimSpace(q)
	if s == "" {
		return Search{}, nil
	}
	if utf8.RuneCountInString(s) < minSearchRunes {
		return Search{}, &ValidationError{Fields: []FieldError{{Field: "q", Code: CodeTooShort}}}
	}
	s = strings.ToLower(s)
	var esc strings.Builder
	for _, r := range s {
		if r == '\\' || r == '%' || r == '_' {
			esc.WriteByte('\\')
		}
		esc.WriteRune(r)
	}
	out := Search{Pattern: "%" + esc.String() + "%"}

	var digits strings.Builder
	phoneLike := true
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digits.WriteRune(r)
		case r == '+' || r == ' ' || r == '-' || r == '.' || r == '(' || r == ')':
		default:
			phoneLike = false
		}
	}
	if phoneLike && digits.Len() >= minSearchRunes {
		out.Digits = "%" + digits.String() + "%"
	}
	return out, nil
}
