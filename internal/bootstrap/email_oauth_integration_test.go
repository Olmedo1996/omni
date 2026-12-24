//go:build integration

package bootstrap_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/email/emailtest"
	"github.com/Olmedo1996/omni/internal/modules/channels/email/oauth"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type oauthEnv struct {
	t      *testing.T
	e      *testkit.Env
	mail   *emailtest.Server
	fake   *emailtest.OAuth
	srv    *httptest.Server
	admin  *testkit.Client
	tenant string
	tid    uuid.UUID
}

func newOAuthEmail(t *testing.T) *oauthEnv {
	t.Helper()
	mail, err := emailtest.Start("127.0.0.1:0", "127.0.0.1:0", mailbox, "clave")
	require.NoError(t, err)
	t.Cleanup(mail.Close)
	fake := emailtest.NewOAuth(mail, oauth.DevClientID, oauth.DevClientSecret)
	srv := httptest.NewServer(fake.Handler())
	t.Cleanup(srv.Close)
	e := testkit.New(t, func(c *config.Config) {
		c.Email = config.Email{Enabled: true, PollInterval: time.Second, AllowPrivateNetwork: true,
			OAuth: config.EmailOAuth{DevURL: srv.URL, DevIMAP: mail.IMAPAddr, DevSMTP: mail.SMTPAddr}}
	})
	tenant := e.Company("Acme", nil)
	admin := e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	admin.Activate(tenant)
	return &oauthEnv{t: t, e: e, mail: mail, fake: fake, srv: srv, admin: admin, tenant: tenant.String(), tid: tenant}
}

// connect starts at provider (reconnecting inbox when set), plays the browser at the fake
// provider and returns where omni sends the browser after the callback.
func (w *oauthEnv) connect(c *testkit.Client, provider, inbox string, allow bool) string {
	w.t.Helper()
	body := `{}`
	if inbox != "" {
		body = `{"inbox_id":"` + inbox + `"}`
	}
	start := testkit.Decode[struct {
		URL string `json:"url"`
	}](w.t, c.Do(http.MethodPost, "/api/v1/email-oauth/"+provider+"/start", body), http.StatusOK)
	u, err := url.Parse(start.URL)
	require.NoError(w.t, err)
	require.True(w.t, strings.HasPrefix(start.URL, w.srv.URL+"/oauth/"+provider+"/authorize?"), start.URL)
	q := u.Query()
	require.Equal(w.t, "S256", q.Get("code_challenge_method"))
	cb := url.Values{"state": {q.Get("state")}}
	if allow {
		u.Path = strings.Replace(u.Path, "/authorize", "/allow", 1)
		noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		res, err := noFollow.Get(u.String())
		require.NoError(w.t, err)
		_ = res.Body.Close()
		back, err := url.Parse(res.Header.Get("Location"))
		require.NoError(w.t, err)
		require.True(w.t, strings.HasSuffix(back.Path, "/api/v1/email-oauth/"+provider+"/callback"), back.String())
		cb.Set("code", back.Query().Get("code"))
	} else {
		cb.Set("error", "access_denied")
	}
	rec := c.Do(http.MethodGet, "/api/v1/email-oauth/"+provider+"/callback?"+cb.Encode(), "")
	require.Equal(w.t, http.StatusFound, rec.Code, rec.Body.String())
	return rec.Header().Get("Location")
}

func inboxOf(t *testing.T, location string) string {
	t.Helper()
	rest, ok := strings.CutPrefix(location, "/settings/inboxes/")
	require.True(t, ok, location)
	id, _, _ := strings.Cut(rest, "?")
	return id
}

// Spec 0044 §12: a mailbox connected with the fake Google reads and sends mail with
// XOAUTH2; an expired token is renewed and stored; a revoked grant leaves the credentials
// invalid and reconnecting fixes them; a callback used twice, another person and a
// cancelled sign-in create nothing.
func TestEmailOAuth_ConnectReadSendRenewReconnect(t *testing.T) {
	w := newOAuthEmail(t)

	providers := testkit.Decode[struct {
		Providers []string `json:"providers"`
	}](t, w.admin.Do(http.MethodGet, "/api/v1/email-oauth/providers", ""), http.StatusOK)
	assert.Equal(t, []string{"google", "microsoft"}, providers.Providers)

	// Cancelled at the provider: back to the form, nothing created.
	assert.Equal(t, "/settings/inboxes/new?channel=email&oauth_error=denied", w.connect(w.admin, "google", "", false))
	require.Equal(t, 0, w.e.Count(`SELECT count(*) FROM inboxes WHERE tenant_id = $1`, w.tenant))

	w.fake.SetExpiry(time.Minute) // shorter than RenewBefore: every use renews
	loc := w.connect(w.admin, "google", "", true)
	require.Contains(t, loc, "?connected=1")
	inbox := inboxOf(t, loc)
	var cfg string
	require.NoError(t, w.e.DB.Pool.QueryRow(t.Context(),
		`SELECT c.config::text FROM channel_connections c JOIN inboxes i ON i.connection_id = c.id WHERE i.id = $1`, inbox).Scan(&cfg))
	assert.Contains(t, cfg, `"auth": "google"`)
	assert.NotContains(t, cfg, "token")
	require.Equal(t, 0, w.e.Count(`SELECT count(*) FROM email_oauth_attempts WHERE tenant_id = $1`, w.tenant))

	// The same address again: no second inbox.
	again := w.connect(w.admin, "microsoft", "", true)
	assert.Equal(t, "/settings/inboxes/"+inbox+"?oauth_error=already_connected", again)

	// Read with XOAUTH2 and the renewal stored.
	e := &emailEnv{t: t, e: w.e, srv: w.mail, admin: w.admin, tenant: w.tenant, inbox: inbox}
	w.e.WithWorker()
	e.deliver(emailtest.Mail{From: "Ana <ana@cliente.test>", To: mailbox, Subject: "Hola", MessageID: "o1@cliente.test", Text: "Hola por OAuth"})
	conv := e.conversation("ana@cliente.test")
	require.Equal(t, "Hola por OAuth", e.incoming(conv, 1)[0].Body)
	waitFor(t, "a renewal", func() bool { return w.fake.Renewals() > 0 })

	// And send with XOAUTH2.
	testkit.Decode[emailMsg](t, w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages", `{"kind":"message","body":"Respuesta","client_message_id":"o-1"}`), http.StatusCreated)
	waitFor(t, "the reply sent", func() bool { return len(w.mail.Sent()) == 1 })

	// The owner removes omni at the provider: the credentials end up invalid.
	w.fake.Revoke()
	waitFor(t, "invalid credentials", func() bool {
		return w.e.Count(`SELECT count(*) FROM channel_connections WHERE tenant_id = $1 AND credentials_state = 'invalid'`, w.tenant) == 1
	})

	// Reconnecting fixes them, with the same conversations.
	assert.Equal(t, "/settings/inboxes/"+inbox+"?reconnected=1", w.connect(w.admin, "google", inbox, true))
	require.Equal(t, 0, w.e.Count(`SELECT count(*) FROM channel_connections WHERE tenant_id = $1 AND credentials_state = 'invalid'`, w.tenant))
	e.deliver(emailtest.Mail{From: "Ana <ana@cliente.test>", To: mailbox, Subject: "Re: Hola", MessageID: "o2@cliente.test",
		InReplyTo: "o1@cliente.test", Text: "Sigo aquí"})
	require.Len(t, e.incoming(conv, 2), 2)

	// Reconnecting with the other provider is refused before leaving omni.
	require.Equal(t, "not_oauth_inbox", testkit.Code(t, w.admin.Do(http.MethodPost, "/api/v1/email-oauth/microsoft/start",
		`{"inbox_id":"`+inbox+`"}`), http.StatusUnprocessableEntity))
}

// Spec 0044 §6: a state is used once and only by whoever started it, in their company.
func TestEmailOAuth_StateIsOnceAndPersonal(t *testing.T) {
	w := newOAuthEmail(t)
	other := w.e.Login(mustUser(w.e, "otra@example.com", w.tid, "admin"))
	other.Activate(w.tid)

	start := testkit.Decode[struct {
		URL string `json:"url"`
	}](t, w.admin.Do(http.MethodPost, "/api/v1/email-oauth/google/start", `{}`), http.StatusOK)
	u, _ := url.Parse(start.URL)
	state := u.Query().Get("state")
	cb := "/api/v1/email-oauth/google/callback?state=" + url.QueryEscape(state) + "&code=whatever"
	// Another person of the company cannot finish it, and it is spent.
	rec := other.Do(http.MethodGet, cb, "")
	require.Equal(t, http.StatusFound, rec.Code)
	assert.Contains(t, rec.Header().Get("Location"), "oauth_error=wrong_session")
	rec = w.admin.Do(http.MethodGet, cb, "")
	assert.Contains(t, rec.Header().Get("Location"), "oauth_error=expired")

	// Two callbacks of one state at once: one trades the code, the other finds nothing.
	start = testkit.Decode[struct {
		URL string `json:"url"`
	}](t, w.admin.Do(http.MethodPost, "/api/v1/email-oauth/google/start", `{}`), http.StatusOK)
	u, _ = url.Parse(start.URL)
	cb = "/api/v1/email-oauth/google/callback?state=" + url.QueryEscape(u.Query().Get("state")) + "&code=whatever"
	var wg sync.WaitGroup
	locs := make([]string, 2)
	for i := range locs {
		wg.Go(func() { locs[i] = w.admin.Do(http.MethodGet, cb, "").Header().Get("Location") })
	}
	wg.Wait()
	expired := 0
	for _, l := range locs {
		if strings.Contains(l, "oauth_error=expired") {
			expired++
		}
	}
	assert.Equal(t, 1, expired, locs)

	// Not configured: no start.
	require.NotEqual(t, http.StatusOK, w.admin.Do(http.MethodPost, "/api/v1/email-oauth/yahoo/start", `{}`).Code)
}
