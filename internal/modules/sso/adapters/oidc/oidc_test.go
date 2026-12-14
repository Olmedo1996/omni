package oidc_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/sso/adapters/oidc"
	"github.com/Olmedo1996/omni/internal/modules/sso/app"
	"github.com/Olmedo1996/omni/internal/modules/sso/ssotest"
)

const callback = "http://omni.test/api/v1/auth/sso/callback"

func start(t *testing.T) (*ssotest.Provider, app.ProviderConfig) {
	t.Helper()
	fake := ssotest.New(
		ssotest.User{Subject: "u-ana", Email: "ana@acme.test", EmailVerified: true, Name: "Ana Pérez", Groups: []string{"soporte"}},
		ssotest.User{Subject: "u-beto", Email: "beto@acme.test", Name: "Beto"},
	)
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	fake.SetIssuer(srv.URL)
	return fake, app.ProviderConfig{
		Issuer: srv.URL, ClientID: ssotest.ClientID, ClientSecret: ssotest.ClientSecret,
		RedirectURL: callback, Scopes: []string{"openid", "email", "profile"}, GroupsClaim: "groups",
	}
}

func devClient() *oidc.Client { return oidc.New(oidc.Options{AllowPrivate: true, AllowHTTP: true}) }

// login runs the authorization step as the user picked in the fake and returns the code.
func login(t *testing.T, c *oidc.Client, pc app.ProviderConfig, user, nonce, verifier string) string {
	t.Helper()
	auth, err := c.AuthURL(context.Background(), pc, "state-1", nonce, verifier)
	if err != nil {
		t.Fatalf("AuthURL: %v", err)
	}
	u, _ := url.Parse(auth)
	if q := u.Query(); q.Get("nonce") != nonce || q.Get("code_challenge_method") != "S256" || q.Get("state") != "state-1" {
		t.Fatalf("authorization URL lacks nonce, PKCE or state: %s", auth)
	}
	q := u.Query()
	q.Set("fake_user", user)
	u.RawQuery = q.Encode()
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := noFollow.Get(u.String())
	if err != nil {
		t.Fatalf("authorize: %v", err)
	}
	_ = resp.Body.Close()
	loc, err := resp.Location()
	if err != nil {
		t.Fatalf("authorize did not redirect: %d", resp.StatusCode)
	}
	return loc.Query().Get("code")
}

const verifier = "verifier-0123456789-0123456789-0123456789-abc"

func TestDiscoverReadsKeysAndPKCE(t *testing.T) {
	_, pc := start(t)
	d, err := devClient().Discover(context.Background(), pc.Issuer)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if d.KeyCount != 1 || !d.SupportsPKCE || d.TokenEndpoint != pc.Issuer+"/token" {
		t.Fatalf("unexpected discovery %+v", d)
	}
}

func TestExchangeReturnsVerifiedClaims(t *testing.T) {
	_, pc := start(t)
	c := devClient()
	code := login(t, c, pc, "u-ana", "nonce-1", verifier)
	cl, err := c.Exchange(context.Background(), pc, code, verifier)
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	if cl.Subject != "u-ana" || cl.Email != "ana@acme.test" || cl.EmailVerified == nil || !*cl.EmailVerified ||
		cl.Nonce != "nonce-1" || cl.Name != "Ana Pérez" || len(cl.Groups) != 1 || cl.Groups[0] != "soporte" {
		t.Fatalf("unexpected claims %+v", cl)
	}
}

func TestExchangeRefusesAReusedCodeAndAWrongVerifier(t *testing.T) {
	_, pc := start(t)
	c := devClient()
	code := login(t, c, pc, "u-beto", "n", verifier)
	if _, err := c.Exchange(context.Background(), pc, code, "another-verifier-0123456789-0123456789-xyz"); !isProtocol(err) {
		t.Fatalf("wrong verifier: want a protocol error, got %v", err)
	}
	code = login(t, c, pc, "u-beto", "n", verifier)
	if _, err := c.Exchange(context.Background(), pc, code, verifier); err != nil {
		t.Fatalf("first use: %v", err)
	}
	if _, err := c.Exchange(context.Background(), pc, code, verifier); !isProtocol(err) {
		t.Fatalf("reused code: want a protocol error, got %v", err)
	}
}

func TestExchangeRejectsBadIDTokens(t *testing.T) {
	for name, tamper := range map[string]ssotest.Tamper{
		"expired":      {Expired: true},
		"other client": {Audience: "someone-else"},
		"unknown key":  {OtherKey: true},
	} {
		t.Run(name, func(t *testing.T) {
			fake, pc := start(t)
			c := devClient()
			code := login(t, c, pc, "u-ana", "n", verifier)
			fake.TamperNext(tamper)
			if _, err := c.Exchange(context.Background(), pc, code, verifier); !isProtocol(err) {
				t.Fatalf("want a protocol error, got %v", err)
			}
		})
	}
}

func TestExchangeFollowsAKeyRotation(t *testing.T) {
	fake, pc := start(t)
	c := devClient()
	if _, err := c.Exchange(context.Background(), pc, login(t, c, pc, "u-ana", "n", verifier), verifier); err != nil {
		t.Fatalf("before rotation: %v", err)
	}
	fake.RotateKeys(false)
	if _, err := c.Exchange(context.Background(), pc, login(t, c, pc, "u-ana", "n", verifier), verifier); err != nil {
		t.Fatalf("after rotation: %v", err)
	}
}

func TestExchangeMapsAnOutageToUnavailable(t *testing.T) {
	fake, pc := start(t)
	c := devClient()
	code := login(t, c, pc, "u-ana", "n", verifier)
	fake.FailTokens(true)
	if _, err := c.Exchange(context.Background(), pc, code, verifier); !errors.Is(err, app.ErrProviderUnavailable) {
		t.Fatalf("want ErrProviderUnavailable, got %v", err)
	}
}

func TestPrivateAddressesAndHTTPAreRefusedByDefault(t *testing.T) {
	_, pc := start(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := oidc.New(oidc.Options{AllowHTTP: true}).Discover(ctx, pc.Issuer); !errors.Is(err, app.ErrBlockedAddress) {
		t.Fatalf("loopback issuer: want ErrBlockedAddress, got %v", err)
	}
	if _, err := oidc.New(oidc.Options{AllowPrivate: true}).Discover(ctx, pc.Issuer); !isProtocol(err) {
		t.Fatalf("http issuer without AllowHTTP: want a protocol error, got %v", err)
	}
}

func TestClaimsFromAcceptsStringFlagsAndGroups(t *testing.T) {
	cl := oidc.ClaimsFrom(map[string]any{"email": " a@b.test ", "email_verified": "TRUE", "roles": "admins"}, "roles")
	if cl.Email != "a@b.test" || cl.EmailVerified == nil || !*cl.EmailVerified || len(cl.Groups) != 1 {
		t.Fatalf("unexpected %+v", cl)
	}
	if cl := oidc.ClaimsFrom(map[string]any{"email": "x@y.test"}, ""); cl.EmailVerified != nil || cl.Groups != nil {
		t.Fatalf("absent flags must stay unknown: %+v", cl)
	}
}

func isProtocol(err error) bool {
	var pe *app.ProtocolError
	return errors.As(err, &pe)
}
