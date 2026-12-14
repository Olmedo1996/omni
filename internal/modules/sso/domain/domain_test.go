package domain_test

import (
	"errors"
	"net"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/sso/domain"
)

func code(err error) string {
	var fe *domain.FieldError
	if errors.As(err, &fe) {
		return fe.Field + ":" + fe.Code
	}
	return ""
}

func TestBuildIssuerFromTemplates(t *testing.T) {
	ok := []struct {
		in   domain.IssuerInput
		dev  bool
		want string
	}{
		{domain.IssuerInput{Kind: domain.KindGoogleWorkspace}, false, "https://accounts.google.com"},
		{domain.IssuerInput{Kind: domain.KindEntraID, DirectoryID: " 72F988BF-86F1-41AF-91AB-2D7CD011DB47 "}, false,
			"https://login.microsoftonline.com/72f988bf-86f1-41af-91ab-2d7cd011db47/v2.0"},
		{domain.IssuerInput{Kind: domain.KindEntraID, DirectoryID: "Contoso.com"}, false, "https://login.microsoftonline.com/contoso.com/v2.0"},
		{domain.IssuerInput{Kind: domain.KindKeycloak, BaseURL: "https://sso.acme.com/", Realm: "acme"}, false, "https://sso.acme.com/realms/acme"},
		{domain.IssuerInput{Kind: domain.KindOkta, Issuer: "acme.okta.com"}, false, "https://acme.okta.com"},
		{domain.IssuerInput{Kind: domain.KindOIDC, Issuer: "http://127.0.0.1:9097/"}, true, "http://127.0.0.1:9097"},
	}
	for _, c := range ok {
		got, err := domain.BuildIssuer(c.in, c.dev)
		if err != nil || got != c.want {
			t.Errorf("BuildIssuer(%+v) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
	bad := []struct {
		in   domain.IssuerInput
		want string
	}{
		{domain.IssuerInput{Kind: domain.KindEntraID, DirectoryID: "common"}, "directory_id:" + domain.CodeMultiTenantDirectory},
		{domain.IssuerInput{Kind: domain.KindEntraID, DirectoryID: "organizations"}, "directory_id:" + domain.CodeMultiTenantDirectory},
		{domain.IssuerInput{Kind: domain.KindKeycloak, BaseURL: "https://sso.acme.com", Realm: "a/b"}, "realm:" + domain.CodeInvalid},
		{domain.IssuerInput{Kind: domain.KindOIDC, Issuer: "http://idp.acme.com"}, "issuer:"},
		{domain.IssuerInput{Kind: domain.KindOIDC, Issuer: "https://user:pw@idp.acme.com"}, "issuer:"},
		{domain.IssuerInput{Kind: domain.KindOIDC, Issuer: "https://idp.acme.com/?x=1"}, "issuer:"},
		{domain.IssuerInput{Kind: domain.KindOIDC, Issuer: ""}, "issuer:" + domain.CodeRequired},
		{domain.IssuerInput{Kind: "saml"}, "kind:" + domain.CodeInvalid},
	}
	for _, c := range bad {
		_, err := domain.BuildIssuer(c.in, false)
		if got := code(err); got == "" || got[:len(c.want)] != c.want {
			t.Errorf("BuildIssuer(%+v) error %q; want prefix %q", c.in, got, c.want)
		}
	}
}

func TestIsPrivateIP(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254", "::1", "fd00::1", "fe80::1", "0.0.0.0", "100.64.0.1"} {
		if !domain.IsPrivateIP(net.ParseIP(ip)) {
			t.Errorf("%s should be private", ip)
		}
	}
	for _, ip := range []string{"8.8.8.8", "142.250.0.1", "2606:4700::1111"} {
		if domain.IsPrivateIP(net.ParseIP(ip)) {
			t.Errorf("%s should be public", ip)
		}
	}
}

func TestDomainsAndEmails(t *testing.T) {
	if d, err := domain.NormalizeDomain(" Acme.COM. "); err != nil || d != "acme.com" {
		t.Fatalf("NormalizeDomain = %q, %v", d, err)
	}
	if d, err := domain.NormalizeDomain("bücher.de"); err != nil || d != "xn--bcher-kva.de" {
		t.Fatalf("IDN domain = %q, %v", d, err)
	}
	for _, d := range []string{"", "localhost", "a b.com", "-acme.com"} {
		if _, err := domain.NormalizeDomain(d); err == nil {
			t.Errorf("NormalizeDomain(%q) should fail", d)
		}
	}
	if e, err := domain.NormalizeEmail(" Ana.Perez@ACME.com "); err != nil || e != "Ana.Perez@acme.com" {
		t.Fatalf("NormalizeEmail = %q, %v", e, err)
	}
	for _, e := range []string{"ana", "@acme.com", "ana@", "a na@acme.com"} {
		if _, err := domain.NormalizeEmail(e); err == nil {
			t.Errorf("NormalizeEmail(%q) should fail", e)
		}
	}
	if !domain.IsPublicDomain("gmail.com") || domain.IsPublicDomain("acme.com") {
		t.Fatal("public domain list")
	}
	if !domain.AutoVerifiedInDevelopment("acme.test") || !domain.AutoVerifiedInDevelopment("example.com") ||
		domain.AutoVerifiedInDevelopment("acme.com") || domain.AutoVerifiedInDevelopment("test.com") {
		t.Fatal("reserved test domains")
	}
	tok := domain.NewVerificationToken()
	if !domain.HasVerificationRecord([]string{"v=spf1 -all", " " + domain.VerificationPrefix + tok + " "}, tok) ||
		domain.HasVerificationRecord([]string{domain.VerificationPrefix + "other"}, tok) {
		t.Fatal("verification record")
	}
}

func TestStateCarriesTheCompanyAndRejectsForgeries(t *testing.T) {
	tenant := uuid.New()
	s := domain.NewState(tenant)
	got, ok := domain.ParseState(s.Value)
	if !ok || got.TenantID != tenant {
		t.Fatalf("ParseState = %+v, %v", got, ok)
	}
	if domain.NewState(tenant).Value == s.Value {
		t.Fatal("two states must differ")
	}
	for _, v := range []string{"", "short", s.Value + "x", s.Value[:20], "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"} {
		if _, ok := domain.ParseState(v); ok {
			t.Errorf("ParseState(%q) should fail", v)
		}
	}
}

func TestSafeNext(t *testing.T) {
	for in, want := range map[string]string{
		"/inbox":               "/inbox",
		"/settings/security?x": "/settings/security?x",
		"//evil.com":           "",
		"/\\evil.com":          "",
		"https://evil.com":     "",
		"/api/v1/me":           "",
		"/a\nb":                "",
		"":                     "",
	} {
		if got := domain.SafeNext(in); got != want {
			t.Errorf("SafeNext(%q) = %q; want %q", in, got, want)
		}
	}
}

func TestSettingsValidateAndMapping(t *testing.T) {
	s := domain.DefaultSettings()
	s.RoleMapping = []domain.MappingRule{{Group: " soporte ", Role: "agent"}, {Group: "jefes", Role: "supervisor"}, {Group: "ti", Role: "admin"}}
	if err := s.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if s.RoleMapping[0].Group != "soporte" {
		t.Fatal("groups are trimmed")
	}
	if r := s.MappedRole([]string{"soporte", "jefes"}); r != "supervisor" {
		t.Fatalf("strongest role wins, got %q", r)
	}
	if r := s.MappedRole([]string{"otros"}); r != "" {
		t.Fatalf("no match, got %q", r)
	}
	bad := domain.DefaultSettings()
	bad.SessionMaxHours, bad.DefaultRole, bad.RequireGroup = 0, "owner", true
	var ve *domain.ValidationError
	if err := bad.Validate(); !errors.As(err, &ve) {
		t.Fatalf("want a ValidationError, got %v", err)
	}
}

func TestAllows(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	tenant := uuid.NewString()
	open := domain.DefaultSettings()
	only := domain.DefaultSettings()
	only.SSOOnly = true
	ssoHere := domain.Session{OIDC: true, TenantID: tenant, AuthenticatedAt: now.Add(-time.Hour)}
	password := domain.Session{AuthenticatedAt: now.Add(-time.Minute)}

	cases := []struct {
		name string
		s    domain.Settings
		role string
		sess domain.Session
		want bool
	}{
		{"passwords allowed", open, domain.RoleAgent, password, true},
		{"sso only refuses a password", only, domain.RoleAgent, password, false},
		{"sso only accepts its own provider", only, domain.RoleAgent, ssoHere, true},
		{"another company's provider does not count", only, domain.RoleAgent, domain.Session{OIDC: true, TenantID: uuid.NewString(), AuthenticatedAt: now}, false},
		{"sso session too old", only, domain.RoleAgent, domain.Session{OIDC: true, TenantID: tenant, AuthenticatedAt: now.Add(-13 * time.Hour)}, false},
		{"admins keep passwords by default", only, domain.RoleAdmin, password, true},
	}
	adminsToo := only
	adminsToo.SSOAppliesToAdmins = true
	cases = append(cases, struct {
		name string
		s    domain.Settings
		role string
		sess domain.Session
		want bool
	}{"admins too when asked", adminsToo, domain.RoleAdmin, password, false})
	noPasswords := domain.DefaultSettings()
	noPasswords.PasswordLoginEnabled = false
	cases = append(cases, struct {
		name string
		s    domain.Settings
		role string
		sess domain.Session
		want bool
	}{"password method off restricts too", noPasswords, domain.RoleSupervisor, password, false})

	for _, c := range cases {
		if got := c.s.Allows(tenant, c.role, c.sess, now); got != c.want {
			t.Errorf("%s: Allows = %v; want %v", c.name, got, c.want)
		}
	}
}
