package isolation

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/sso/ssotest"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// Configure is the configuration of the world: company sign-in (spec 0022) against a fake
// provider on a local http server, with .test domains verified without DNS, and file
// storage (spec 0029) in an in-memory bucket.
func Configure(c *config.Config) {
	c.SSO = config.SSO{Enabled: true, AllowPrivateNetwork: true, DevelopmentRules: true}
	c.Storage = config.Storage{
		Endpoint: bucketURL(), Bucket: bucketName, AccessKey: "test", SecretKey: "test", ForcePathStyle: true,
		MaxBytes: config.DefaultAttachmentsMaxMB << 20, MapTilesURL: config.DefaultMapTilesURL,
	}
	configureNotifications(c)
	configureAI(c)
	configurePayments(c)
	configureCalls(c)
	// Spec 0044: both mailbox providers offered, pointed at a fake nobody calls (starting a
	// sign-in reaches no provider).
	c.Email.AllowPrivateNetwork = true
	c.Email.OAuth = config.EmailOAuth{DevURL: "http://127.0.0.1:9", DevIMAP: "127.0.0.1:9", DevSMTP: "127.0.0.1:9"}
}

var (
	issuerOnce sync.Once
	issuer     string
)

// fakeIssuer starts, once per test binary, the fake provider every company connects to.
func fakeIssuer() string {
	issuerOnce.Do(func() {
		fake := ssotest.New(ssotest.User{Subject: "u-1", Email: "person@example.test", EmailVerified: true, Name: "Person"})
		srv := httptest.NewServer(fake)
		fake.SetIssuer(srv.URL)
		issuer = srv.URL
	})
	return issuer
}

// ssoModule registers the operations, job and tables of spec 0022 (company sign-in).
func ssoModule() Module {
	provider := Ref(func(c Company) uuid.UUID { return c.SSOProviderID })
	draft := Ref(func(c Company) uuid.UUID { return c.SSODraftProviderID })
	verified := Ref(func(c Company) uuid.UUID { return c.SSODomainID })
	pending := Ref(func(c Company) uuid.UUID { return c.SSOPendingDomainID })
	// Every seeded provider and the settings row are at version 1.
	ifMatch := func(Company) map[string]string { return map[string]string{"If-Match": `"1"`} }

	return Module{
		Name: "sso",
		Seed: seedSSO,
		Operations: []Operation{
			{ID: "getAuthSettings", Class: Tenant},
			{ID: "updateAuthSettings", Class: Tenant, Headers: ifMatch,
				Body: func(Company) map[string]any {
					return map[string]any{
						"password_login_enabled": true, "sso_only": false, "sso_applies_to_admins": false,
						"session_max_hours": 8, "auto_provision": true, "default_role": "agent",
						"role_mapping": []any{}, "require_group": false,
					}
				}},
			{ID: "listAuthProviders", Class: Tenant},
			{ID: "createAuthProvider", Class: Tenant, Body: func(c Company) map[string]any { return providerBody(c, "new") }},
			{ID: "getAuthProvider", Class: Tenant, PathIDs: map[string]Ref{"id": provider}},
			{ID: "updateAuthProvider", Class: Tenant, PathIDs: map[string]Ref{"id": provider}, Headers: ifMatch,
				Body: func(c Company) map[string]any { return map[string]any{"display_name": c.Mark + " renamed"} }},
			{ID: "deleteAuthProvider", Class: Tenant, PathIDs: map[string]Ref{"id": draft}, Headers: ifMatch},
			{ID: "checkAuthProvider", Class: Tenant, PathIDs: map[string]Ref{"id": provider},
				ReadOnly: "it reads the provider's discovery document and keys and stores nothing"},
			{ID: "startAuthProviderTest", Class: Tenant, PathIDs: map[string]Ref{"id": draft}},
			{ID: "listAuthDomains", Class: Tenant},
			{ID: "addAuthDomain", Class: Tenant,
				Body: func(c Company) map[string]any { return map[string]any{"domain": testDomain(c)} }},
			{ID: "deleteAuthDomain", Class: Tenant, PathIDs: map[string]Ref{"id": verified}},
			{ID: "verifyAuthDomain", Class: Tenant, PathIDs: map[string]Ref{"id": pending}},
			{ID: "listMySSOLinks", Class: Tenant},
			{ID: "startSSOLink", Class: Tenant, PathIDs: map[string]Ref{"provider_id": provider}},

			{ID: "discoverSSO", Class: Public, CompanyRef: NoCompanyRef,
				Body: func(Company) map[string]any { return map[string]any{"email": "someone@example.com"} }},
			{ID: "getSSOTenantLogin", Class: Public, CompanyRef: HasCompanyRef, Attack: attackSSOTenantLogin},
			{ID: "startSSOLogin", Class: Public, CompanyRef: HasCompanyRef, Attack: attackStartSSOLogin,
				Plain: map[string]string{"tenant_id": id.New().String(), "provider_id": id.New().String()}},
			{ID: "ssoCallback", Class: Public, CompanyRef: HasCompanyRef, Attack: attackSSOCallback,
				Plain: map[string]string{"state": "not-a-state", "code": "x"}},
		},
		Jobs: []Job{
			// It walks every company in its own transactions; its args carry none.
			{Kind: "sso.cleanup_attempts", Class: SystemJob},
			// Spec 0023: visits each company in its own transactions.
			{Kind: "sso.reencrypt_secrets", Class: SystemJob},
		},
	}
}

func providerBody(c Company, name string) map[string]any {
	return map[string]any{
		"kind": "oidc", "display_name": c.Mark + " " + name, "issuer": map[string]any{"issuer": fakeIssuer()},
		"client_id": ssotest.ClientID, "client_secret": ssotest.ClientSecret,
	}
}

// testDomain is a new .test domain of the company: development rules verify it without DNS.
func testDomain(c Company) string { return fmt.Sprintf("%s-%s.test", c.Mark, id.New().String()[:13]) }

// seedSSO gives a company, through the API as its admin, an active provider, a draft one,
// a verified and a pending domain, its settings row and a login attempt.
func seedSSO(e *testkit.Env, c *Company) {
	t := e.T
	t.Helper()
	admin := e.Login(c.AdminEmail)
	admin.Activate(c.ID)
	created := func(rec *httptest.ResponseRecorder) uuid.UUID {
		t.Helper()
		return testkit.Decode[struct {
			ID uuid.UUID `json:"id"`
		}](t, rec, http.StatusCreated).ID
	}
	post := func(path string, body map[string]any) *httptest.ResponseRecorder {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		return admin.Do(http.MethodPost, path, string(raw))
	}
	c.SSOProviderID = created(post("/api/v1/tenant/auth-providers", providerBody(*c, "sso")))
	c.SSODraftProviderID = created(post("/api/v1/tenant/auth-providers", providerBody(*c, "draft")))
	// As if the admin had tested it; the version stays 1.
	e.Exec(`UPDATE tenant_auth_providers SET status = 'active', tested_at = now() WHERE id = $1`, c.SSOProviderID)

	c.SSODomainID = created(post("/api/v1/tenant/auth-domains", map[string]any{"domain": testDomain(*c)}))
	rec := admin.Do(http.MethodPost, "/api/v1/tenant/auth-domains/"+c.SSODomainID.String()+"/verify", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	c.SSOPendingDomainID = created(post("/api/v1/tenant/auth-domains", map[string]any{"domain": testDomain(*c)}))

	e.Exec(`INSERT INTO tenant_auth_settings (tenant_id) VALUES ($1) ON CONFLICT DO NOTHING`, c.ID)
	// A login that was started and not finished. A test-login would bump the provider's version.
	rec = e.Anon().Do(http.MethodGet, "/api/v1/auth/sso/start?tenant_id="+c.ID.String()+"&provider_id="+c.SSOProviderID.String(), "")
	require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
}

// The login page of a company is public by design (the link "Entrar con SSO" of the
// company): it shows the active providers' names and nothing of their configuration, and
// a company that does not exist answers like one without providers.
func attackSSOTenantLogin(t *testing.T, w *World) {
	get := func(tenant uuid.UUID) *httptest.ResponseRecorder {
		return w.Env.Anon().Do(http.MethodGet, "/api/v1/auth/sso/tenants/"+tenant.String(), "")
	}
	missing := id.New()
	rec := get(missing)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.JSONEq(t, `{"password_allowed":true,"providers":[]}`, rec.Body.String())

	rec = get(w.B.ID)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	require.Contains(t, body, w.B.SSOProviderID.String())
	require.NotContains(t, body, w.B.SSODraftProviderID.String(), "a draft is not offered")
	for _, secret := range []string{fakeIssuer(), ssotest.ClientID, ssotest.ClientSecret, w.B.SSODomainID.String()} {
		require.NotContains(t, body, secret)
	}
}

// A login names a company and one of its providers: any other pair finds nothing and
// leaves no attempt behind.
func attackStartSSOLogin(t *testing.T, w *World) {
	start := func(tenant, provider uuid.UUID) *httptest.ResponseRecorder {
		return w.Env.Anon().Do(http.MethodGet, "/api/v1/auth/sso/start?tenant_id="+tenant.String()+"&provider_id="+provider.String(), "")
	}
	aBefore, bBefore := w.Snapshot(w.A), w.Snapshot(w.B)
	refused := start(w.B.ID, id.New()).Header().Get("Location")
	require.True(t, strings.HasPrefix(refused, "/login?error="), refused)
	for _, pair := range [][2]uuid.UUID{{w.B.ID, w.A.SSOProviderID}, {w.A.ID, w.B.SSOProviderID}} {
		rec := start(pair[0], pair[1])
		require.Equal(t, http.StatusFound, rec.Code)
		require.Equal(t, refused, rec.Header().Get("Location"))
	}
	require.Equal(t, aBefore, w.Snapshot(w.A))
	require.Equal(t, bBefore, w.Snapshot(w.B))

	// Control: a company's own pair goes to its provider.
	a := w.NewA()
	rec := start(a.ID, a.SSOProviderID)
	require.Equal(t, http.StatusFound, rec.Code)
	require.True(t, strings.HasPrefix(rec.Header().Get("Location"), fakeIssuer()+"/authorize?"), rec.Header().Get("Location"))
}

// The state of a callback carries its company. A forged state naming B finds nothing and
// consumes nothing of B.
func attackSSOCallback(t *testing.T, w *World) {
	callback := func(state string) *httptest.ResponseRecorder {
		return w.Env.Anon().Do(http.MethodGet, "/api/v1/auth/sso/callback?error=access_denied&state="+url.QueryEscape(state), "")
	}
	forged := make([]byte, 48)
	copy(forged, w.B.ID[:])
	bBefore := w.Snapshot(w.B)
	rec := callback(base64.RawURLEncoding.EncodeToString(forged))
	require.Equal(t, http.StatusFound, rec.Code)
	require.Equal(t, "/login?error=sso_failed", rec.Header().Get("Location"))
	require.Equal(t, bBefore, w.Snapshot(w.B))

	// Control: the real state of a login of A is found and used up.
	a := w.NewA()
	loc, err := url.Parse(w.Env.Anon().Do(http.MethodGet,
		"/api/v1/auth/sso/start?tenant_id="+a.ID.String()+"&provider_id="+a.SSOProviderID.String(), "").Header().Get("Location"))
	require.NoError(t, err)
	before := w.Env.Count(`SELECT count(*) FROM sso_login_attempts WHERE tenant_id = $1`, a.ID)
	callback(loc.Query().Get("state"))
	require.Equal(t, before-1, w.Env.Count(`SELECT count(*) FROM sso_login_attempts WHERE tenant_id = $1`, a.ID))
}
