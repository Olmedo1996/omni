package oauth_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/channels/email"
	"github.com/Olmedo1996/omni/internal/modules/channels/email/emailtest"
	"github.com/Olmedo1996/omni/internal/modules/channels/email/oauth"
)

const redirect = "http://omni.test/api/v1/email-oauth/callback"

func setup(t *testing.T) (*emailtest.Server, *emailtest.OAuth, map[string]oauth.Provider) {
	t.Helper()
	mail, err := emailtest.Start("127.0.0.1:0", "127.0.0.1:0", "Soporte@Empresa.test", "clave")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mail.Close)
	fake := emailtest.NewOAuth(mail, oauth.DevClientID, oauth.DevClientSecret)
	srv := httptest.NewServer(fake.Handler())
	t.Cleanup(srv.Close)
	ps := oauth.Providers(oauth.Settings{DevURL: srv.URL, DevIMAP: mail.IMAPAddr, DevSMTP: mail.SMTPAddr})
	return mail, fake, ps
}

// authorize plays the browser: it opens the URL, presses Allow and returns the code.
func authorize(t *testing.T, u string) (code, state string) {
	t.Helper()
	c := &http.Client{CheckRedirect: func(r *http.Request, _ []*http.Request) error {
		if strings.HasPrefix(r.URL.String(), redirect) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	page, err := url.Parse(u)
	if err != nil {
		t.Fatal(err)
	}
	page.Path = strings.Replace(page.Path, "/authorize", "/allow", 1)
	res, err := c.Get(page.String())
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	back, err := url.Parse(res.Header.Get("Location"))
	if err != nil || back.Query().Get("code") == "" {
		t.Fatalf("no code in %q", res.Header.Get("Location"))
	}
	return back.Query().Get("code"), back.Query().Get("state")
}

func TestProviders_OnlyConfigured(t *testing.T) {
	ps := oauth.Providers(oauth.Settings{GoogleClientID: "g", GoogleClientSecret: "s"})
	if _, ok := ps[email.AuthGoogle]; !ok || len(ps) != 1 {
		t.Fatalf("got %v", ps)
	}
	g := ps[email.AuthGoogle]
	if g.Mail.IMAP.Host != "imap.gmail.com" || g.Mail.SMTP.Port != 465 {
		t.Fatalf("servers %+v", g.Mail)
	}
	u, _ := url.Parse(g.AuthCodeURL("st", strings.Repeat("v", 43), redirect, ""))
	q := u.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("access_type") != "offline" || q.Get("prompt") != "consent" ||
		!strings.Contains(q.Get("scope"), "https://mail.google.com/") || q.Get("state") != "st" {
		t.Fatalf("auth url %s", u)
	}
	ms := oauth.Providers(oauth.Settings{MicrosoftClientID: "m", MicrosoftTenant: "contoso.onmicrosoft.com"})[email.AuthMicrosoft]
	if !strings.Contains(ms.AuthURL, "/contoso.onmicrosoft.com/") || ms.Mail.SMTP.Security != email.SecurityStartTLS {
		t.Fatalf("microsoft %+v", ms)
	}
	if len(oauth.Providers(oauth.Settings{})) != 0 {
		t.Fatal("nothing configured offers nothing")
	}
}

func TestExchangeRefreshAndLogin(t *testing.T) {
	ctx := context.Background()
	mail, fake, ps := setup(t)
	for _, name := range []string{email.AuthGoogle, email.AuthMicrosoft} {
		t.Run(name, func(t *testing.T) {
			p := ps[name]
			verifier := strings.Repeat("a", 43)
			code, state := authorize(t, p.AuthCodeURL("s1", verifier, redirect, ""))
			if state != "s1" {
				t.Fatalf("state %q", state)
			}
			if _, err := p.Exchange(ctx, code, strings.Repeat("b", 43), redirect); err == nil {
				t.Fatal("a wrong verifier must fail")
			}
			code, _ = authorize(t, p.AuthCodeURL("s2", verifier, redirect, ""))
			g, err := p.Exchange(ctx, code, verifier, redirect)
			if err != nil {
				t.Fatal(err)
			}
			if g.Address != "soporte@empresa.test" || g.Login == "" || g.Token.Refresh == "" || g.Token.Expiry.Before(time.Now()) {
				t.Fatalf("grant %+v", g)
			}
			n := email.Network{AllowPrivate: true}
			srv := p.Mail.IMAP
			srv.Username, srv.Token = g.Login, g.Token.Access
			r, err := n.OpenIMAP(ctx, srv)
			if err != nil {
				t.Fatalf("imap: %v", err)
			}
			r.Close()
			smtp := p.Mail.SMTP
			smtp.Username, smtp.Token = g.Login, g.Token.Access
			if err := n.CheckSMTP(ctx, smtp); err != nil {
				t.Fatalf("smtp: %v", err)
			}
			srv.Token = "not-a-token"
			if _, err := n.OpenIMAP(ctx, srv); !errors.Is(err, email.ErrLoginFailed) {
				t.Fatalf("a bad token: %v", err)
			}
			tok, err := p.Refresh(ctx, g.Token.Refresh)
			if err != nil || tok.Access == "" {
				t.Fatalf("refresh %+v %v", tok, err)
			}
			if rotated := tok.Refresh != ""; rotated != (name == email.AuthMicrosoft) {
				t.Fatalf("rotation %q", tok.Refresh)
			}
		})
	}
	fake.Revoke()
	_ = mail
	if _, err := ps[email.AuthGoogle].Refresh(ctx, "anything"); !errors.Is(err, oauth.ErrRevoked) {
		t.Fatalf("revoked: %v", err)
	}
}
