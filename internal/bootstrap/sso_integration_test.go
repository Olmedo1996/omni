//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/sso/ssotest"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type ssoProvider struct {
	ID       string  `json:"id"`
	Status   string  `json:"status"`
	Version  int32   `json:"version"`
	TestedAt *string `json:"tested_at"`
	Linked   int     `json:"linked_count"`
}

type ssoEnv struct {
	t      *testing.T
	e      *testkit.Env
	fake   *ssotest.Provider
	tenant uuid.UUID
	admin  *testkit.Client
	prov   ssoProvider
}

// The users of the fake provider. Ana is the company admin, with the same email.
var ssoUsers = []ssotest.User{
	{Subject: "u-ana", Email: "ana@acme.test", EmailVerified: true, Name: "Ana Admin"},
	{Subject: "u-beto", Email: "beto@acme.test", EmailVerified: true, Name: "Beto Nuevo", Locale: "es", Groups: []string{"soporte"}},
	{Subject: "u-caro", Email: "caro@acme.test", EmailVerified: false, Name: "Caro Sin Verificar"},
	{Subject: "u-dani", Email: "dani@otra.test", EmailVerified: true, Name: "Dani de Otra"},
}

func ssoConfig(c *config.Config) {
	c.SSO = config.SSO{Enabled: true, AllowPrivateNetwork: true, DevelopmentRules: true}
}

// newSSO builds the API with a fake provider and a company "Acme" whose admin has
// created (not yet tested) an OIDC provider.
func newSSO(t *testing.T) *ssoEnv {
	t.Helper()
	fake := ssotest.New(ssoUsers...)
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	fake.SetIssuer(srv.URL)
	e := testkit.New(t, ssoConfig)
	tenant := e.Company("Acme", nil)
	admin := e.Login(mustUser(e, "ana@acme.test", tenant, "admin"))
	admin.Activate(tenant)
	w := &ssoEnv{t: t, e: e, fake: fake, tenant: tenant, admin: admin}
	w.prov = testkit.Decode[ssoProvider](t, admin.Do(http.MethodPost, "/api/v1/tenant/auth-providers", `{
		"kind":"oidc","display_name":"Acme SSO","issuer":{"issuer":"`+srv.URL+`"},
		"client_id":"`+ssotest.ClientID+`","client_secret":"`+ssotest.ClientSecret+`","groups_claim":"groups"}`),
		http.StatusCreated)
	require.Equal(t, "draft", w.prov.Status)
	return w
}

// ready verifies acme.test, tests the provider with the admin's account and turns it on.
func (w *ssoEnv) ready() {
	w.t.Helper()
	w.verifyDomain(w.admin, "acme.test", http.StatusOK)
	res := w.callback(w.admin, w.startTest(), "u-ana")
	require.Equal(w.t, "/settings/security/sign-in?tested=1", res.Header().Get("Location"))
	w.admin.Cookies = mergeCookies(w.admin.Cookies, res.Result().Cookies())
	for _, k := range w.admin.Cookies {
		if k.Name == "omni_csrf" {
			w.admin.CSRF = k.Value
		}
	}
	w.setStatus("active", http.StatusOK)
}

func (w *ssoEnv) verifyDomain(c *testkit.Client, d string, status int) {
	w.t.Helper()
	dom := testkit.Decode[struct {
		ID string `json:"id"`
	}](w.t, c.Do(http.MethodPost, "/api/v1/tenant/auth-domains", `{"domain":"`+d+`"}`), http.StatusCreated)
	rec := c.Do(http.MethodPost, "/api/v1/tenant/auth-domains/"+dom.ID+"/verify", "")
	require.Equal(w.t, status, rec.Code, rec.Body.String())
}

func (w *ssoEnv) setStatus(status string, want int) {
	w.t.Helper()
	// A test login changes the provider (tested_at): read its current version first.
	w.prov = testkit.Decode[ssoProvider](w.t, w.admin.Do(http.MethodGet, "/api/v1/tenant/auth-providers/"+w.prov.ID, ""), http.StatusOK)
	w.admin.Extra = map[string]string{"If-Match": `"` + strconv.Itoa(int(w.prov.Version)) + `"`}
	defer func() { w.admin.Extra = nil }()
	rec := w.admin.Do(http.MethodPatch, "/api/v1/tenant/auth-providers/"+w.prov.ID, `{"status":"`+status+`"}`)
	require.Equal(w.t, want, rec.Code, rec.Body.String())
	if want == http.StatusOK {
		require.NoError(w.t, json.Unmarshal(rec.Body.Bytes(), &w.prov))
	}
}

func (w *ssoEnv) startTest() string {
	w.t.Helper()
	return testkit.Decode[struct {
		RedirectURL string `json:"redirect_url"`
	}](w.t, w.admin.Do(http.MethodPost, "/api/v1/tenant/auth-providers/"+w.prov.ID+"/test-login", ""), http.StatusOK).RedirectURL
}

// start is the login button: GET /auth/sso/start answers 302 to the provider.
func (w *ssoEnv) start(c *testkit.Client) string {
	w.t.Helper()
	rec := c.Do(http.MethodGet, "/api/v1/auth/sso/start?tenant_id="+w.tenant.String()+"&provider_id="+w.prov.ID+"&next=/inbox", "")
	require.Equal(w.t, http.StatusFound, rec.Code, rec.Body.String())
	return rec.Header().Get("Location")
}

// pick signs in at the fake provider as user and returns omni's callback path.
func (w *ssoEnv) pick(authURL, user string) string {
	w.t.Helper()
	u, err := url.Parse(authURL)
	require.NoError(w.t, err)
	q := u.Query()
	q.Set("fake_user", user)
	u.RawQuery = q.Encode()
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := noFollow.Get(u.String())
	require.NoError(w.t, err)
	_ = resp.Body.Close()
	require.Equal(w.t, http.StatusFound, resp.StatusCode)
	cb, err := resp.Location()
	require.NoError(w.t, err)
	require.Equal(w.t, "/api/v1/auth/sso/callback", cb.Path)
	return cb.RequestURI()
}

func (w *ssoEnv) callback(c *testkit.Client, authURL, user string) *httptest.ResponseRecorder {
	w.t.Helper()
	return w.deliver(c, w.pick(authURL, user))
}

func (w *ssoEnv) deliver(c *testkit.Client, callbackPath string) *httptest.ResponseRecorder {
	w.t.Helper()
	rec := c.Do(http.MethodGet, callbackPath, "")
	require.Equal(w.t, http.StatusFound, rec.Code, rec.Body.String())
	require.Equal(w.t, "no-store", rec.Header().Get("Cache-Control"))
	return rec
}

// browser turns the cookies of a callback into a signed-in client.
func (w *ssoEnv) browser(rec *httptest.ResponseRecorder) *testkit.Client {
	w.t.Helper()
	c := w.e.Anon()
	c.Cookies = rec.Result().Cookies()
	for _, k := range c.Cookies {
		if k.Name == "omni_csrf" {
			c.CSRF = k.Value
		}
	}
	require.NotEmpty(w.t, c.CSRF, "the callback opened a session")
	var me struct {
		ID    uuid.UUID `json:"id"`
		Email string    `json:"email"`
	}
	require.NoError(w.t, json.Unmarshal(c.Do(http.MethodGet, "/api/v1/me", "").Body.Bytes(), &me))
	c.UserID = me.ID
	return c
}

func mergeCookies(old, fresh []*http.Cookie) []*http.Cookie {
	byName := map[string]*http.Cookie{}
	var order []string
	for _, k := range append(append([]*http.Cookie{}, old...), fresh...) {
		if _, ok := byName[k.Name]; !ok {
			order = append(order, k.Name)
		}
		byName[k.Name] = k
	}
	out := make([]*http.Cookie, 0, len(order))
	for _, n := range order {
		out = append(out, byName[n])
	}
	return out
}

func (w *ssoEnv) loginError(rec *httptest.ResponseRecorder) string {
	w.t.Helper()
	u, err := url.Parse(rec.Header().Get("Location"))
	require.NoError(w.t, err)
	for _, k := range rec.Result().Cookies() {
		require.NotEqual(w.t, "omni_csrf", k.Name, "a failed callback opens no session")
	}
	return u.Query().Get("error")
}

// Spec 0022 §4 and §12: the admin connects a provider, tests it, verifies the domain and
// turns it on; a new employee then enters with no sign-up, joins with the mapped role and
// lands where the login asked.
func TestSSO_NewEmployeeSignsInWithoutSignup(t *testing.T) {
	w := newSSO(t)
	w.setStatus("active", http.StatusUnprocessableEntity) // not tested yet
	w.ready()
	require.NotNil(t, w.prov.TestedAt)

	settings := testkit.Decode[struct {
		Version int32 `json:"version"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/tenant/auth-settings", ""), http.StatusOK)
	w.admin.Extra = map[string]string{"If-Match": `"` + strconv.Itoa(int(settings.Version)) + `"`}
	rec := w.admin.Do(http.MethodPut, "/api/v1/tenant/auth-settings", `{"password_login_enabled":true,"sso_only":false,
		"sso_applies_to_admins":false,"session_max_hours":12,"auto_provision":true,"default_role":"agent",
		"role_mapping":[{"group":"soporte","role":"supervisor"}],"require_group":false}`)
	w.admin.Extra = nil
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	// The login page finds the company from the email.
	opts := testkit.Decode[struct {
		TenantID  string `json:"tenant_id"`
		Providers []struct {
			StartURL string `json:"start_url"`
		} `json:"providers"`
	}](t, w.e.Anon().Do(http.MethodPost, "/api/v1/auth/sso/discover", `{"email":"beto@acme.test"}`), http.StatusOK)
	require.Equal(t, w.tenant.String(), opts.TenantID)
	require.Len(t, opts.Providers, 1)

	res := w.callback(w.e.Anon(), w.start(w.e.Anon()), "u-beto")
	require.Equal(t, "/inbox", res.Header().Get("Location"))
	beto := w.browser(res)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM users WHERE email = 'beto@acme.test'`))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM memberships WHERE tenant_id = $1 AND user_id = $2 AND role = 'supervisor'`, w.tenant, beto.UserID))
	require.Equal(t, http.StatusOK, beto.Do(http.MethodGet, "/api/v1/inboxes", "").Code)

	// Sign-up with an email of the company now points to SSO.
	rec = w.e.Anon().Do(http.MethodPost, "/api/v1/auth/signup", `{"email":"eva@acme.test","password":"`+testkit.Password+`","display_name":"Eva"}`)
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	require.Equal(t, "sso_required", testkit.ProblemDetail(t, rec)["code"])

	// A second login reuses the same user and identity.
	w.browser(w.callback(w.e.Anon(), w.start(w.e.Anon()), "u-beto"))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM auth_identities WHERE sso_provider_id = $1 AND subject = 'u-beto'`, w.prov.ID))
}

// §5.3: the provider may only vouch for emails of domains the company verified, and
// never for an email it says is unverified.
func TestSSO_RefusesUnverifiedEmailsAndDomains(t *testing.T) {
	w := newSSO(t)
	w.ready()
	require.Equal(t, "not_provisioned", w.loginError(w.callback(w.e.Anon(), w.start(w.e.Anon()), "u-dani")))
	require.Equal(t, "not_provisioned", w.loginError(w.callback(w.e.Anon(), w.start(w.e.Anon()), "u-caro")))
	require.Equal(t, 0, w.e.Count(`SELECT count(*) FROM users WHERE email IN ('dani@otra.test','caro@acme.test')`))
}

// §6: an attempt works once, the nonce must match, and a provider that is down gives a
// clear error.
func TestSSO_StateNonceAndOutages(t *testing.T) {
	w := newSSO(t)
	w.ready()

	cb := w.pick(w.start(w.e.Anon()), "u-beto")
	w.browser(w.deliver(w.e.Anon(), cb))
	require.Equal(t, "sso_failed", w.loginError(w.deliver(w.e.Anon(), cb)), "a used state")

	cb = w.pick(w.start(w.e.Anon()), "u-beto")
	w.fake.TamperNext(ssotest.Tamper{Nonce: "someone-elses-nonce"})
	require.Equal(t, "sso_failed", w.loginError(w.deliver(w.e.Anon(), cb)), "a changed nonce")

	cb = w.pick(w.start(w.e.Anon()), "u-beto")
	w.fake.TamperNext(ssotest.Tamper{Expired: true})
	require.Equal(t, "sso_failed", w.loginError(w.deliver(w.e.Anon(), cb)), "an expired token")

	cb = w.pick(w.start(w.e.Anon()), "u-beto")
	w.fake.FailTokens(true)
	require.Equal(t, "provider_unavailable", w.loginError(w.deliver(w.e.Anon(), cb)))
	w.fake.FailTokens(false)

	w.fake.RotateKeys(false)
	w.browser(w.callback(w.e.Anon(), w.start(w.e.Anon()), "u-beto"))

	forged := "/api/v1/auth/sso/callback?state=" + url.QueryEscape("not-a-state") + "&code=x"
	require.Equal(t, "sso_failed", w.loginError(w.deliver(w.e.Anon(), forged)))
}

// §5.5: with "SSO only", a password session cannot act on the company; admins keep their
// password unless the company says otherwise.
func TestSSO_SSOOnlyStopsPasswordSessions(t *testing.T) {
	w := newSSO(t)
	mustUser(w.e, "beto@acme.test", w.tenant, "agent")
	beto := w.e.Login("beto@acme.test")
	beto.Activate(w.tenant)

	// Turning it on needs an active provider, a verified domain and the admin's own SSO
	// session.
	put := func(c *testkit.Client, version int32, body string) *httptest.ResponseRecorder {
		c.Extra = map[string]string{"If-Match": `"` + strconv.Itoa(int(version)) + `"`}
		defer func() { c.Extra = nil }()
		return c.Do(http.MethodPut, "/api/v1/tenant/auth-settings", body)
	}
	only := `{"password_login_enabled":true,"sso_only":true,"sso_applies_to_admins":false,"session_max_hours":12,
		"auto_provision":true,"default_role":"agent","role_mapping":[],"require_group":false}`
	rec := put(w.admin, 1, only)
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	require.Equal(t, "would_lock_out", testkit.ProblemDetail(t, rec)["code"])

	password := w.e.Login("ana@acme.test") // the admin, signed in with a password
	password.Activate(w.tenant)
	w.ready()
	rec = put(password, 1, only)
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	require.Equal(t, "sso_session_required", testkit.ProblemDetail(t, rec)["code"])
	require.Equal(t, http.StatusOK, put(w.admin, 1, only).Code)

	rec = beto.Do(http.MethodGet, "/api/v1/inboxes", "")
	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	p := testkit.ProblemDetail(t, rec)
	require.Equal(t, "sso_required", p["code"])
	require.Equal(t, http.StatusOK, password.Do(http.MethodGet, "/api/v1/inboxes", "").Code, "admins keep passwords")

	// Beto signs in with the provider: his existing account is linked and works again.
	sso := w.browser(w.callback(w.e.Anon(), w.start(w.e.Anon()), "u-beto"))
	require.Equal(t, beto.UserID, sso.UserID)
	require.Equal(t, http.StatusOK, sso.Do(http.MethodGet, "/api/v1/inboxes", "").Code)

	// The last active provider cannot be switched off while passwords are off.
	w.setStatus("disabled", http.StatusConflict)
}

// §6 and §11: the same state delivered twice at once opens one session; two first logins
// of one new person create one user.
func TestSSO_Concurrency(t *testing.T) {
	w := newSSO(t)
	w.ready()

	cb := w.pick(w.start(w.e.Anon()), "u-beto")
	var mu sync.Mutex
	var sessions int
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			rec := w.e.Anon().Do(http.MethodGet, cb, "")
			for _, k := range rec.Result().Cookies() {
				if k.Name == "omni_csrf" {
					mu.Lock()
					sessions++
					mu.Unlock()
				}
			}
		})
	}
	wg.Wait()
	require.Equal(t, 1, sessions, "one state, one session")

	w.fake.AddUser(ssotest.User{Subject: "u-eva", Email: "eva@acme.test", EmailVerified: true, Name: "Eva"})
	cbs := []string{w.pick(w.start(w.e.Anon()), "u-eva"), w.pick(w.start(w.e.Anon()), "u-eva")}
	codes := make([]string, 2)
	for i := range cbs {
		wg.Go(func() {
			rec := w.e.Anon().Do(http.MethodGet, cbs[i], "")
			codes[i] = rec.Header().Get("Location")
		})
	}
	wg.Wait()
	require.Equal(t, []string{"/inbox", "/inbox"}, codes)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM users WHERE email = 'eva@acme.test'`))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM auth_identities WHERE subject = 'u-eva'`))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM memberships WHERE tenant_id = $1 AND user_id = (SELECT id FROM users WHERE email = 'eva@acme.test')`, w.tenant))
}

// §5.2: a domain belongs to one company. Two companies verifying it at once: one wins,
// the other gets domain_taken. A company cannot see the other's providers.
func TestSSO_DomainsAndProvidersStayInTheirCompany(t *testing.T) {
	w := newSSO(t)
	other := w.e.Company("Otra", nil)
	bob := w.e.Login(mustUser(w.e, "bob@otra.test", other, "admin"))
	bob.Activate(other)

	add := func(c *testkit.Client) string {
		return testkit.Decode[struct {
			ID string `json:"id"`
		}](t, c.Do(http.MethodPost, "/api/v1/tenant/auth-domains", `{"domain":"shared.test"}`), http.StatusCreated).ID
	}
	ids := []string{add(w.admin), add(bob)}
	clients := []*testkit.Client{w.admin, bob}
	got := make([]int, 2)
	var wg sync.WaitGroup
	for i := range clients {
		wg.Go(func() {
			got[i] = clients[i].Do(http.MethodPost, "/api/v1/tenant/auth-domains/"+ids[i]+"/verify", "").Code
		})
	}
	wg.Wait()
	require.ElementsMatch(t, []int{http.StatusOK, http.StatusConflict}, got)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM sso_domain_routes WHERE domain = 'shared.test'`))

	require.Equal(t, http.StatusNotFound, bob.Do(http.MethodGet, "/api/v1/tenant/auth-providers/"+w.prov.ID, "").Code)
	require.Equal(t, http.StatusNotFound, bob.Do(http.MethodPost, "/api/v1/tenant/auth-providers/"+w.prov.ID+"/test-login", "").Code)
	list := testkit.Decode[struct {
		Items []ssoProvider `json:"items"`
	}](t, bob.Do(http.MethodGet, "/api/v1/tenant/auth-providers", ""), http.StatusOK)
	require.Empty(t, list.Items)

	// A login started for another company with this provider's id finds nothing.
	rec := w.e.Anon().Do(http.MethodGet, "/api/v1/auth/sso/start?tenant_id="+other.String()+"&provider_id="+w.prov.ID, "")
	require.Equal(t, http.StatusFound, rec.Code)
	require.True(t, strings.HasPrefix(rec.Header().Get("Location"), "/login?error="), rec.Header().Get("Location"))
}

// Agents cannot manage sign-in.
func TestSSO_OnlyAdminsManageSignIn(t *testing.T) {
	w := newSSO(t)
	agent := w.e.Login(mustUser(w.e, "agente@acme.test", w.tenant, "agent"))
	agent.Activate(w.tenant)
	for _, r := range [][2]string{
		{http.MethodGet, "/api/v1/tenant/auth-settings"},
		{http.MethodGet, "/api/v1/tenant/auth-providers"},
		{http.MethodGet, "/api/v1/tenant/auth-domains"},
	} {
		require.Equal(t, http.StatusForbidden, agent.Do(r[0], r[1], "").Code, r[1])
	}
}
