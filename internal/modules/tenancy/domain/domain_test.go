package domain_test

import (
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
)

func TestPermissionsByRole(t *testing.T) {
	all := []domain.Permission{
		domain.PermTenantRead, domain.PermMembersRead, domain.PermTenantUpdate, domain.PermMembersManage, domain.PermInvitationsManage,
		domain.PermInboxesRead, domain.PermInboxesManage, // spec 0008 §3
		domain.PermContactsRead, domain.PermContactsWrite, domain.PermContactsBlock, domain.PermContactsDelete, domain.PermContactsErase,
		domain.PermConversationsRead, domain.PermConversationsWrite, // spec 0011 §3
		domain.PermTeamsRead, domain.PermTeamsManage, // spec 0019 §3
		domain.PermRepliesRead, domain.PermRepliesWriteOwn, domain.PermRepliesManage, // spec 0024 §3
	}
	// Spec 0004 §3, spec 0008 §3 and spec 0007 §3.
	everyone := []domain.Permission{
		domain.PermTenantRead, domain.PermMembersRead, domain.PermInboxesRead,
		domain.PermContactsRead, domain.PermContactsWrite,
		domain.PermConversationsRead, domain.PermConversationsWrite,
		domain.PermTeamsRead,
		domain.PermRepliesRead, domain.PermRepliesWriteOwn,
	}
	want := map[domain.Role][]domain.Permission{
		domain.RoleAdmin:      all,
		domain.RoleSupervisor: append(append([]domain.Permission{}, everyone...), domain.PermContactsBlock, domain.PermRepliesManage),
		domain.RoleAgent:      everyone,
	}
	for role, perms := range want {
		for _, p := range all {
			require.Equal(t, contains(perms, p), role.Can(p), "%s %s", role, p)
		}
	}
	require.False(t, domain.Role("owner").Can(domain.PermTenantRead), "unknown roles can nothing")
}

func contains(ps []domain.Permission, p domain.Permission) bool {
	for _, x := range ps {
		if x == p {
			return true
		}
	}
	return false
}

func TestParseRole(t *testing.T) {
	for _, r := range []string{"admin", "supervisor", "agent"} {
		got, err := domain.ParseRole(r)
		require.NoError(t, err)
		require.Equal(t, domain.Role(r), got)
	}
	_, err := domain.ParseRole("owner")
	require.Equal(t, &domain.ValidationError{Fields: []domain.FieldError{{Field: "role", Code: "invalid_role"}}}, err)
}

func TestLeavesNoAdmin(t *testing.T) {
	A, S, G := domain.RoleAdmin, domain.RoleSupervisor, domain.RoleAgent
	for _, c := range []struct {
		current, next domain.Role
		admins        int64
		want          bool
	}{
		{A, S, 1, true}, {A, "", 1, true}, // the last admin cannot be demoted, removed or leave
		{A, S, 2, false}, {A, "", 2, false}, // another admin remains
		{A, A, 1, false},                    // no change
		{G, "", 1, false}, {S, A, 1, false}, // not an admin
	} {
		require.Equal(t, c.want, domain.LeavesNoAdmin(c.current, c.next, c.admins), "%+v", c)
	}
}

func TestNormalizeTenantName(t *testing.T) {
	got, err := domain.NormalizeTenantName("name", "  Acme\x00 S.L.\n ")
	require.NoError(t, err)
	require.Equal(t, "Acme S.L.", got)
	_, err = domain.NormalizeTenantName("name", " \t ")
	require.Equal(t, domain.FieldErr("name", "required"), err)
	_, err = domain.NormalizeTenantName("tenant_name", strings.Repeat("ñ", 101))
	require.Equal(t, domain.FieldErr("tenant_name", "too_long"), err)
	_, err = domain.NormalizeTenantName("name", strings.Repeat("ñ", 100))
	require.NoError(t, err)
}

func TestSettingsApply(t *testing.T) {
	s := domain.Settings{Name: "Acme", DefaultLocale: "es", TimeZone: "UTC"}
	name, tz := " Acme 2 ", "Europe/Madrid"
	got, err := s.Apply(domain.SettingsChange{Name: &name, TimeZone: &tz})
	require.NoError(t, err)
	require.Equal(t, domain.Settings{Name: "Acme 2", DefaultLocale: "es", TimeZone: "Europe/Madrid"}, got)

	bad, fr, local := "", "fr", "Local"
	_, err = s.Apply(domain.SettingsChange{Name: &bad, DefaultLocale: &fr, TimeZone: &local})
	require.Equal(t, &domain.ValidationError{Fields: []domain.FieldError{
		{Field: "name", Code: "required"}, {Field: "default_locale", Code: "invalid_locale"}, {Field: "time_zone", Code: "invalid_time_zone"},
	}}, err)
}

func TestInvitationStatusAt(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	exp := now.Add(domain.InvitationTTL)
	require.Equal(t, 7*24*time.Hour, domain.InvitationTTL)
	require.Equal(t, domain.InvitationPending, domain.InvitationStatusAt(nil, nil, exp, now))
	require.Equal(t, domain.InvitationExpired, domain.InvitationStatusAt(nil, nil, exp, exp))
	require.Equal(t, domain.InvitationAccepted, domain.InvitationStatusAt(&now, nil, exp, now))
	require.Equal(t, domain.InvitationRevoked, domain.InvitationStatusAt(nil, &now, exp, exp.Add(time.Hour)))
}

func TestNormalizeEmail(t *testing.T) {
	got, err := domain.NormalizeEmail("  Eva@Example.COM ")
	require.NoError(t, err)
	require.Equal(t, "eva@example.com", got)
	for raw, code := range map[string]string{"": "required", "eva": "invalid_email", "Eva <eva@example.com>": "invalid_email", "eva@localhost": "invalid_email"} {
		_, err := domain.NormalizeEmail(raw)
		require.Equal(t, domain.FieldErr("email", code), err, raw)
	}
}

func TestInvitationToken_RoundTrip(t *testing.T) {
	tid := uuid.MustParse("0190c8a2-0000-7000-8000-00000000000a")
	secret := make([]byte, 32)
	_, _ = rand.Read(secret)
	tok, err := domain.NewInvitationToken(tid, secret)
	require.NoError(t, err)
	require.Len(t, tok.Value, 64)
	got, err := domain.ParseInvitationToken(tok.Value)
	require.NoError(t, err)
	require.Equal(t, tid, got.TenantID)
	require.Equal(t, tok.Hash(), got.Hash())
	require.Len(t, tok.Hash(), 32)

	other, _ := domain.NewInvitationToken(tid, make([]byte, 32))
	require.NotEqual(t, tok.Hash(), other.Hash(), "the hash covers the secret")
	_, err = domain.NewInvitationToken(tid, []byte("short"))
	require.ErrorIs(t, err, domain.ErrInvalidToken)
}

func TestParseInvitationToken_RejectsMalformed(t *testing.T) {
	tok, _ := domain.NewInvitationToken(uuid.New(), make([]byte, 32))
	nilTenant := base64.RawURLEncoding.EncodeToString(make([]byte, 48))
	for _, s := range []string{
		"", "abc", tok.Value[:63], tok.Value + "A", // length
		strings.Replace(tok.Value, tok.Value[:1], "+", 1), // standard alphabet
		tok.Value[:62] + "==",                             // padding
		nilTenant,                                         // no company
	} {
		_, err := domain.ParseInvitationToken(s)
		require.ErrorIs(t, err, domain.ErrInvalidToken, s)
	}
}

func TestSetupCode(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	code := domain.SetupCode(secret)
	require.Equal(t, code, domain.SetupCode(secret), "stable: every process computes the same one")
	require.Regexp(t, `^[A-Z2-7]{4}(-[A-Z2-7]{4}){4}$`, code)
	require.NotEqual(t, code, domain.SetupCode([]byte("another secret, another code....")))

	require.True(t, domain.CheckSetupCode(secret, code))
	require.True(t, domain.CheckSetupCode(secret, strings.ToLower(strings.ReplaceAll(code, "-", " "))))
	require.False(t, domain.CheckSetupCode(secret, ""))
	require.False(t, domain.CheckSetupCode(secret, code[:len(code)-1]))
	require.False(t, domain.CheckSetupCode([]byte("another secret, another code...."), code))
}

func TestLocaleFromAcceptLanguage(t *testing.T) {
	for header, want := range map[string]string{
		"": "es", "en-US,en;q=0.9": "en", "fr-FR, EN;q=0.5, es;q=0.4": "en", "de": "es", "es-AR": "es",
	} {
		require.Equal(t, want, domain.LocaleFromAcceptLanguage(header), header)
	}
}

func TestRequestedLocale(t *testing.T) {
	for header, want := range map[string]string{"": "", "fr-FR,de": "", "de, en-GB": "en", "es": "es"} {
		require.Equal(t, want, domain.RequestedLocale(header), header)
	}
}

func TestNormalizeCustomRole(t *testing.T) {
	r, err := domain.NormalizeCustomRole(domain.CustomRole{Name: "  Agente con informes ", Extra: []domain.Permission{domain.PermReportsRead, domain.PermSLAApply, domain.PermReportsRead}})
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "Agente con informes" || r.Scope != domain.ScopeAll || len(r.Extra) != 2 || r.Extra[0] != domain.PermReportsRead {
		t.Fatalf("got %+v", r)
	}
	for _, p := range []domain.Permission{domain.PermMembersManage, domain.PermInvitationsManage, domain.PermAuthSettingsManage, domain.PermIntegrationsManage, domain.PermAIManage, domain.PermInboxesManage, domain.PermAuditRead, domain.PermContactsErase} {
		if _, err := domain.NormalizeCustomRole(domain.CustomRole{Name: "x", Extra: []domain.Permission{p}}); err == nil {
			t.Fatalf("%s must not be grantable", p)
		}
	}
	if _, err := domain.NormalizeCustomRole(domain.CustomRole{Name: "", Scope: "everything"}); err == nil {
		t.Fatal("empty name and unknown scope must fail")
	}
}

func TestCanWith(t *testing.T) {
	if !domain.CanWith(domain.RoleAgent, []domain.Permission{domain.PermReportsRead}, domain.PermReportsRead) {
		t.Fatal("the extra permission counts")
	}
	if domain.CanWith(domain.RoleAgent, []domain.Permission{domain.PermMembersManage}, domain.PermMembersManage) {
		t.Fatal("a stored admin permission must never count")
	}
	if !domain.CanWith(domain.RoleAgent, nil, domain.PermConversationsWrite) || domain.CanWith(domain.RoleAgent, nil, domain.PermReportsRead) {
		t.Fatal("the agent's own permissions stay as they are")
	}
	if !domain.RoleSupervisor.Can(domain.PermConversationsReassign) || domain.RoleAgent.Can(domain.PermConversationsReassign) {
		t.Fatal("reassign is the supervisor's")
	}
}
