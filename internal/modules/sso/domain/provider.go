// Package domain holds the rules of company sign-in (spec 0022): providers, email
// domains, the company's methods and the role mapping. No I/O.
package domain

import (
	"net"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Kind is the template a provider was created from. It decides which fields the admin
// fills in and how the issuer is built (spec 0022 §4).
type Kind string

// Provider templates.
const (
	KindGoogleWorkspace Kind = "google_workspace"
	KindEntraID         Kind = "entra_id"
	KindKeycloak        Kind = "keycloak"
	KindOkta            Kind = "okta"
	KindOIDC            Kind = "oidc"
)

// ParseKind validates a template name.
func ParseKind(s string) (Kind, error) {
	switch k := Kind(s); k {
	case KindGoogleWorkspace, KindEntraID, KindKeycloak, KindOkta, KindOIDC:
		return k, nil
	}
	return "", FieldErr("kind", CodeInvalid)
}

// Status of a provider: only active ones show on the login page.
type Status string

// Provider statuses.
const (
	StatusDraft    Status = "draft"
	StatusActive   Status = "active"
	StatusDisabled Status = "disabled"
)

// ParseStatus validates a status from a request.
func ParseStatus(s string) (Status, error) {
	switch st := Status(s); st {
	case StatusDraft, StatusActive, StatusDisabled:
		return st, nil
	}
	return "", FieldErr("status", CodeInvalid)
}

// MaxProvidersPerTenant is decision 4 of spec 0022 §15.
const MaxProvidersPerTenant = 5

// GoogleIssuer is the issuer of every Google account, Workspace included.
const GoogleIssuer = "https://accounts.google.com"

// IssuerInput is what the template asks for. Only the fields of the chosen kind count.
type IssuerInput struct {
	Kind Kind
	// Issuer is the full issuer of kinds okta and oidc (okta also takes a bare domain).
	Issuer string
	// DirectoryID is the Entra tenant ID (a GUID or a verified domain of the directory).
	DirectoryID string
	// BaseURL and Realm build a Keycloak issuer.
	BaseURL string
	Realm   string
}

var (
	guidRe  = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	realmRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
)

// BuildIssuer turns the template fields into the issuer URL and checks it. allowHTTP is
// true in development only (APP_ENV=development).
func BuildIssuer(in IssuerInput, allowHTTP bool) (string, error) {
	var issuer, field string
	switch in.Kind {
	case KindGoogleWorkspace:
		return GoogleIssuer, nil
	case KindEntraID:
		field = "directory_id"
		id := strings.TrimSpace(in.DirectoryID)
		switch strings.ToLower(id) {
		case "common", "organizations", "consumers":
			// Multi-tenant endpoints accept any Microsoft account: never for one company.
			return "", FieldErr(field, CodeMultiTenantDirectory)
		}
		if !guidRe.MatchString(id) {
			if _, err := NormalizeDomain(id); err != nil {
				return "", FieldErr(field, CodeInvalid)
			}
		}
		issuer = "https://login.microsoftonline.com/" + strings.ToLower(id) + "/v2.0"
	case KindKeycloak:
		field = "base_url"
		realm := strings.TrimSpace(in.Realm)
		if !realmRe.MatchString(realm) {
			return "", FieldErr("realm", CodeInvalid)
		}
		base := strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
		issuer = base + "/realms/" + realm
	case KindOkta:
		field = "issuer"
		issuer = strings.TrimRight(strings.TrimSpace(in.Issuer), "/")
		if issuer != "" && !strings.Contains(issuer, "://") {
			issuer = "https://" + issuer
		}
	case KindOIDC:
		field = "issuer"
		issuer = strings.TrimRight(strings.TrimSpace(in.Issuer), "/")
	default:
		return "", FieldErr("kind", CodeInvalid)
	}
	if err := ValidateIssuer(issuer, allowHTTP); err != nil {
		return "", FieldErr(field, err.(*FieldError).Code)
	}
	return issuer, nil
}

// ValidateIssuer checks an issuer URL: https (http only in development), a host, no
// credentials, query or fragment, at most 500 characters.
func ValidateIssuer(issuer string, allowHTTP bool) error {
	if issuer == "" {
		return &FieldError{Field: "issuer", Code: CodeRequired}
	}
	if len(issuer) > 500 {
		return &FieldError{Field: "issuer", Code: CodeTooLong}
	}
	u, err := url.Parse(issuer)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return &FieldError{Field: "issuer", Code: CodeInvalidURL}
	}
	switch {
	case u.Scheme == "https":
	case u.Scheme == "http" && allowHTTP:
	default:
		return &FieldError{Field: "issuer", Code: CodeHTTPSRequired}
	}
	if h := u.Hostname(); h == "" || strings.ContainsAny(h, " /") {
		return &FieldError{Field: "issuer", Code: CodeInvalidURL}
	}
	return nil
}

// NormalizeDisplayName trims and checks the button label (1..60 characters).
func NormalizeDisplayName(s string) (string, error) {
	s = strings.TrimSpace(s)
	switch n := utf8.RuneCountInString(s); {
	case n == 0:
		return "", FieldErr("display_name", CodeRequired)
	case n > 60:
		return "", FieldErr("display_name", CodeTooLong)
	}
	return s, nil
}

// NormalizeClientID trims and checks a client ID (1..255 characters, no spaces).
func NormalizeClientID(s string) (string, error) {
	s = strings.TrimSpace(s)
	switch {
	case s == "":
		return "", FieldErr("client_id", CodeRequired)
	case len(s) > 255:
		return "", FieldErr("client_id", CodeTooLong)
	case strings.ContainsAny(s, " \t\r\n"):
		return "", FieldErr("client_id", CodeInvalid)
	}
	return s, nil
}

// ValidateClientSecret checks a client secret (1..2048 bytes). It is never trimmed:
// spaces could be part of it.
func ValidateClientSecret(s string) error {
	switch {
	case s == "":
		return FieldErr("client_secret", CodeRequired)
	case len(s) > 2048:
		return FieldErr("client_secret", CodeTooLong)
	}
	return nil
}

var scopeRe = regexp.MustCompile(`^[\x21\x23-\x5B\x5D-\x7E]{1,100}$`)

// NormalizeScopes returns the scopes with openid first and no duplicates; nil means the
// default openid email profile.
func NormalizeScopes(in []string) ([]string, error) {
	if len(in) == 0 {
		return []string{"openid", "email", "profile"}, nil
	}
	if len(in) > 20 {
		return nil, FieldErr("scopes", CodeTooLong)
	}
	out := []string{"openid"}
	seen := map[string]bool{"openid": true}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if !scopeRe.MatchString(s) {
			return nil, FieldErr("scopes", CodeInvalid)
		}
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out, nil
}

var claimRe = regexp.MustCompile(`^[A-Za-z0-9_:/.\-]{0,100}$`)

// NormalizeGroupsClaim checks the name of the groups claim ("" = no groups).
func NormalizeGroupsClaim(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !claimRe.MatchString(s) {
		return "", FieldErr("groups_claim", CodeInvalid)
	}
	return s, nil
}

// IsPrivateIP reports whether ip is loopback, private, link-local, unspecified or
// another address a provider on the internet never has (spec 0022 §5.1).
func IsPrivateIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() ||
		cgnat.Contains(ip)
}

var cgnat = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}
