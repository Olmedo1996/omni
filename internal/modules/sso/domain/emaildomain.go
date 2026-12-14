package domain

import (
	"crypto/rand"
	"encoding/base32"
	"strings"

	"golang.org/x/net/idna"
)

// VerificationPrefix starts the TXT record value: omni-verification=<token>.
const VerificationPrefix = "omni-verification="

// publicDomains are email providers anybody can sign up at: no company may claim them
// (spec 0022 §5.2).
var publicDomains = map[string]bool{
	"gmail.com": true, "googlemail.com": true, "outlook.com": true, "outlook.es": true,
	"hotmail.com": true, "hotmail.es": true, "live.com": true, "msn.com": true,
	"yahoo.com": true, "yahoo.es": true, "yahoo.com.ar": true, "ymail.com": true,
	"icloud.com": true, "me.com": true, "mac.com": true, "proton.me": true,
	"protonmail.com": true, "pm.me": true, "gmx.com": true, "gmx.net": true, "gmx.de": true,
	"aol.com": true, "yandex.com": true, "yandex.ru": true, "mail.com": true, "mail.ru": true,
	"zoho.com": true, "tutanota.com": true, "tuta.io": true, "fastmail.com": true,
	"hey.com": true, "qq.com": true, "163.com": true, "126.com": true, "naver.com": true,
	"web.de": true, "t-online.de": true, "libero.it": true, "orange.fr": true, "free.fr": true,
}

// IsPublicDomain reports whether d (normalized) is a public email provider.
func IsPublicDomain(d string) bool { return publicDomains[d] }

var domainProfile = idna.New(idna.MapForLookup(), idna.Transitional(false), idna.StrictDomainName(true), idna.BidiRule())

// NormalizeDomain returns d in lowercase ASCII (punycode) without a trailing dot. It
// needs at least two labels.
func NormalizeDomain(d string) (string, error) {
	d = strings.TrimSuffix(strings.TrimSpace(d), ".")
	if d == "" {
		return "", FieldErr("domain", CodeRequired)
	}
	ascii, err := domainProfile.ToASCII(d)
	if err != nil || len(ascii) < 3 || len(ascii) > 253 || !strings.Contains(ascii, ".") {
		return "", FieldErr("domain", CodeInvalidDomain)
	}
	return strings.ToLower(ascii), nil
}

// EmailDomain returns the normalized domain of an email address.
func EmailDomain(email string) (string, error) {
	at := strings.LastIndexByte(email, '@')
	if at <= 0 || at == len(email)-1 {
		return "", FieldErr("email", CodeInvalidEmail)
	}
	d, err := NormalizeDomain(email[at+1:])
	if err != nil {
		return "", FieldErr("email", CodeInvalidEmail)
	}
	return d, nil
}

// NormalizeEmail lowercases the domain part and trims; it checks only the shape.
func NormalizeEmail(email string) (string, error) {
	email = strings.TrimSpace(email)
	if len(email) > 254 {
		return "", FieldErr("email", CodeInvalidEmail)
	}
	d, err := EmailDomain(email)
	if err != nil {
		return "", err
	}
	local := email[:strings.LastIndexByte(email, '@')]
	if local == "" || strings.ContainsAny(local, " \t\r\n") {
		return "", FieldErr("email", CodeInvalidEmail)
	}
	return local + "@" + d, nil
}

// NewVerificationToken returns a random token for the TXT record.
func NewVerificationToken() string {
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	return strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b))
}

// HasVerificationRecord reports whether one of the TXT values is the record of token.
func HasVerificationRecord(txt []string, token string) bool {
	want := VerificationPrefix + token
	for _, v := range txt {
		if strings.TrimSpace(v) == want {
			return true
		}
	}
	return false
}

// AutoVerifiedInDevelopment reports whether d is a reserved test name (RFC 2606/6761)
// that development verifies without DNS: .test, .example, .localhost, .invalid and
// example.com/org/net.
func AutoVerifiedInDevelopment(d string) bool {
	for _, tld := range []string{".test", ".example", ".localhost", ".invalid"} {
		if strings.HasSuffix(d, tld) {
			return true
		}
	}
	switch d {
	case "example.com", "example.org", "example.net":
		return true
	}
	return false
}
