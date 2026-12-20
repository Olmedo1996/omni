//go:build integration

package bootstrap_test

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // RFC 6238, as authenticator apps compute it
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

type mfaSetup struct {
	OTPAuthURL string `json:"otpauth_url"`
	Secret     string `json:"secret"`
	QRSVG      string `json:"qr_svg"`
}

// nowCode is the code an authenticator app shows now for the secret of setup.
func nowCode(t *testing.T, s mfaSetup) string {
	t.Helper()
	u, err := url.Parse(s.OTPAuthURL)
	require.NoError(t, err)
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(u.Query().Get("secret"))
	require.NoError(t, err)
	return totp(secret, time.Now())
}

// totp is RFC 6238 as an authenticator app computes it (6 digits, 30 s).
func totp(secret []byte, now time.Time) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(now.Unix()/30)) //nolint:gosec // positive
	mac := hmac.New(sha1.New, secret)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[off:off+4])&0x7fffffff)%1_000_000)
}

// mfaSettings turns the company's two-step requirement on or off with c.
func mfaSettings(t *testing.T, c *testkit.Client, on bool) *httptest.ResponseRecorder {
	t.Helper()
	settings := testkit.Decode[struct {
		Version int32 `json:"version"`
	}](t, c.Do(http.MethodGet, "/api/v1/tenant/auth-settings", ""), http.StatusOK)
	c.Extra = map[string]string{"If-Match": `"` + strconv.Itoa(int(settings.Version)) + `"`}
	defer func() { c.Extra = nil }()
	return c.Do(http.MethodPut, "/api/v1/tenant/auth-settings", `{"password_login_enabled":true,"sso_only":false,
		"sso_applies_to_admins":false,"session_max_hours":12,"auto_provision":true,"default_role":"agent",
		"role_mapping":[],"require_group":false,"mfa_required":`+strconv.FormatBool(on)+`}`)
}

// mfaView reads the two-step fields of the company's sign-in settings.
func mfaView(t *testing.T, c *testkit.Client) (withoutMFA int, canRequire bool) {
	t.Helper()
	v := testkit.Decode[struct {
		MembersWithoutMFA int  `json:"members_without_mfa"`
		CanRequireMFA     bool `json:"can_require_mfa"`
	}](t, c.Do(http.MethodGet, "/api/v1/tenant/auth-settings", ""), http.StatusOK)
	return v.MembersWithoutMFA, v.CanRequireMFA
}

// The journey of spec 0036: an admin turns two-step sign-in on for herself and requires it;
// a member without it can only reach the profile until they set it up at the next login; the
// admin sees it and can reset it; someone in two companies cannot be reset by one admin.
func TestMFA_CompanyRequirementJourney(t *testing.T) {
	e := testkit.New(t)
	tenant := e.Company("Acme", nil)
	other := e.Company("Otra", nil)
	admin := e.Login(mustUser(e, "ana@example.com", tenant, "admin"))
	admin.Activate(tenant)
	agent := e.Login(mustUser(e, "beto@example.com", tenant, "agent"))
	agent.Activate(tenant)
	both := e.Login(mustUser(e, "caro@example.com", tenant, "agent"))
	e.Exec(`INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, 'agent')`, other, both.UserID)
	both.Activate(tenant)

	// Requiring it without having it is refused.
	rec := mfaSettings(t, admin, true)
	require.Equal(t, "mfa_required_for_admin", testkit.Code(t, rec, http.StatusConflict))
	without, can := mfaView(t, admin)
	require.Equal(t, 3, without)
	require.False(t, can, "the screen greys the box out until the admin has her own")

	// Ana turns it on: password, then a code of the app, then the backup codes once.
	rec = admin.Do(http.MethodPost, "/api/v1/me/mfa", `{"password":"wrong password"}`)
	require.Equal(t, "invalid_credentials", testkit.Code(t, rec, http.StatusUnauthorized))
	setup := testkit.Decode[mfaSetup](t, admin.Do(http.MethodPost, "/api/v1/me/mfa", `{"password":"`+testkit.Password+`"}`), http.StatusOK)
	require.Contains(t, setup.QRSVG, "<svg")
	codes := testkit.Decode[struct {
		BackupCodes []string `json:"backup_codes"`
	}](t, admin.Do(http.MethodPost, "/api/v1/me/mfa/verify", `{"code":"`+nowCode(t, setup)+`"}`), http.StatusOK)
	require.Len(t, codes.BackupCodes, 10)

	rec = mfaSettings(t, admin, true)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	without, can = mfaView(t, admin)
	require.Equal(t, 2, without, "Beto and Caro still lack it")
	require.True(t, can)

	// Beto's open session can no longer act on the company, but can reach the profile.
	rec = agent.Do(http.MethodGet, "/api/v1/tenant", "")
	require.Equal(t, "mfa_enrollment_required", testkit.Code(t, rec, http.StatusForbidden))
	require.Equal(t, http.StatusOK, agent.Do(http.MethodGet, "/api/v1/me", "").Code)
	status := testkit.Decode[struct {
		Enabled    bool        `json:"enabled"`
		RequiredBy []uuid.UUID `json:"required_by"`
	}](t, agent.Do(http.MethodGet, "/api/v1/me/mfa", ""), http.StatusOK)
	require.False(t, status.Enabled)
	require.Equal(t, []uuid.UUID{tenant}, status.RequiredBy)

	// At the next login the password opens the setup, not a session.
	anon := e.Anon()
	rec = anon.Do(http.MethodPost, "/api/v1/auth/login", `{"email":"beto@example.com","password":"`+testkit.Password+`"}`)
	ch := testkit.Decode[struct {
		Challenge string `json:"challenge"`
		Mode      string `json:"mode"`
	}](t, rec, http.StatusAccepted)
	require.Equal(t, "enroll", ch.Mode)
	require.Empty(t, rec.Result().Cookies(), "no session cookie before the second step")
	enroll := testkit.Decode[mfaSetup](t, anon.Do(http.MethodPost, "/api/v1/auth/login/mfa/enroll", `{"challenge":"`+ch.Challenge+`"}`), http.StatusOK)
	rec = anon.Do(http.MethodPost, "/api/v1/auth/login/mfa", `{"challenge":"`+ch.Challenge+`","code":"000000"}`)
	require.Equal(t, "invalid_mfa_code", testkit.Code(t, rec, http.StatusUnauthorized))
	rec = anon.Do(http.MethodPost, "/api/v1/auth/login/mfa", `{"challenge":"`+ch.Challenge+`","code":"`+nowCode(t, enroll)+`"}`)
	done := testkit.Decode[struct {
		BackupCodes []string `json:"backup_codes"`
	}](t, rec, http.StatusOK)
	require.Len(t, done.BackupCodes, 10)
	beto := &testkit.Client{Env: e, Cookies: rec.Result().Cookies(), UserID: agent.UserID}
	for _, k := range beto.Cookies {
		if k.Name == "omni_csrf" {
			beto.CSRF = k.Value
		}
	}
	beto.Activate(tenant)
	require.Equal(t, http.StatusOK, beto.Do(http.MethodGet, "/api/v1/tenant", "").Code)

	// The company requires it, so Beto cannot turn it off.
	rec = beto.Do(http.MethodPost, "/api/v1/me/mfa/disable", `{"password":"`+testkit.Password+`","backup_code":"`+done.BackupCodes[0]+`"}`)
	require.Equal(t, "mfa_required_by_tenant", testkit.Code(t, rec, http.StatusConflict))

	// Ana sees who has it on, and resets Beto, who belongs to no other company.
	members := testkit.Decode[struct {
		Items []struct {
			UserID     uuid.UUID `json:"user_id"`
			MFAEnabled *bool     `json:"mfa_enabled"`
		} `json:"items"`
	}](t, admin.Do(http.MethodGet, "/api/v1/tenant/members", ""), http.StatusOK)
	on := map[uuid.UUID]bool{}
	for _, m := range members.Items {
		require.NotNil(t, m.MFAEnabled, "an admin sees the status")
		on[m.UserID] = *m.MFAEnabled
	}
	require.True(t, on[agent.UserID])
	require.False(t, on[both.UserID])
	rec = admin.Do(http.MethodPost, "/api/v1/tenant/members/"+agent.UserID.String()+"/mfa/reset", "")
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String()+e.Logs.String())
	require.Equal(t, http.StatusUnauthorized, beto.Do(http.MethodGet, "/api/v1/me", "").Code, "the reset closed the sessions")

	// Caro belongs to another company too: this admin cannot reset her.
	rec = admin.Do(http.MethodPost, "/api/v1/tenant/members/"+both.UserID.String()+"/mfa/reset", "")
	require.Equal(t, "mfa_other_companies", testkit.Code(t, rec, http.StatusConflict))

	// An agent cannot reset anyone, and does not see the status of others.
	rec = both.Do(http.MethodPost, "/api/v1/tenant/members/"+admin.UserID.String()+"/mfa/reset", "")
	require.Equal(t, http.StatusForbidden, rec.Code)
}
