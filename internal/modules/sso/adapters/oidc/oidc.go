// Package oidc implements the sso OIDC port with go-oidc and x/oauth2 (ADR-0031).
// Every request goes through an HTTP client that refuses private addresses (spec 0022
// §5.1), checked on the dialed IP so a DNS answer cannot point it inside the network.
package oidc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"syscall"
	"time"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/Olmedo1996/omni/internal/modules/sso/app"
	"github.com/Olmedo1996/omni/internal/modules/sso/domain"
)

const (
	requestTimeout = 10 * time.Second
	providerTTL    = time.Hour
	maxBody        = 1 << 20
)

var errBlocked = errors.New("sso: dial to a private address refused")

// Options configures the client.
type Options struct {
	// AllowPrivate lets issuers resolve to private addresses (OIDC_ALLOW_PRIVATE_NETWORK,
	// for an on-premises Keycloak or AD FS).
	AllowPrivate bool
	// AllowHTTP accepts http:// issuers and endpoints (development only).
	AllowHTTP bool
}

// Client implements app.OIDC.
type Client struct {
	opts Options
	http *http.Client

	mu    sync.Mutex
	cache map[string]cached
}

type cached struct {
	p       *gooidc.Provider
	fetched time.Time
}

var _ app.OIDC = (*Client)(nil)

// New builds a Client.
func New(opts Options) *Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: control(opts.AllowPrivate)}
	tr := &http.Transport{
		Proxy:                 nil, // a proxy would hide the dialed address
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: requestTimeout,
		MaxIdleConns:          20,
		IdleConnTimeout:       90 * time.Second,
	}
	c := &Client{opts: opts, cache: map[string]cached{}}
	c.http = &http.Client{
		Transport: tr,
		Timeout:   requestTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("sso: too many redirects")
			}
			return c.checkScheme(req.URL)
		},
	}
	return c
}

func control(allowPrivate bool) func(network, address string, _ syscall.RawConn) error {
	return func(_, address string, _ syscall.RawConn) error {
		if allowPrivate {
			return nil
		}
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return errBlocked
		}
		ip := net.ParseIP(host)
		if ip == nil || domain.IsPrivateIP(ip) {
			return errBlocked
		}
		return nil
	}
}

func (c *Client) checkScheme(u *url.URL) error {
	if u.Scheme == "https" || (c.opts.AllowHTTP && u.Scheme == "http") {
		return nil
	}
	return &app.ProtocolError{Reason: "insecure_endpoint"}
}

func (c *Client) ctx(ctx context.Context) context.Context {
	ctx = gooidc.ClientContext(ctx, c.http)
	return context.WithValue(ctx, oauth2.HTTPClient, c.http)
}

// provider returns the cached discovery of issuer, fetching it when stale.
func (c *Client) provider(ctx context.Context, issuer string, fresh bool) (*gooidc.Provider, error) {
	c.mu.Lock()
	e, ok := c.cache[issuer]
	c.mu.Unlock()
	if ok && !fresh && time.Since(e.fetched) < providerTTL {
		return e.p, nil
	}
	u, err := url.Parse(issuer)
	if err != nil {
		return nil, &app.ProtocolError{Reason: "invalid_issuer"}
	}
	if err := c.checkScheme(u); err != nil {
		return nil, err
	}
	p, err := gooidc.NewProvider(c.ctx(ctx), issuer)
	if err != nil {
		return nil, classify(err, "discovery_failed")
	}
	ep := p.Endpoint()
	for _, raw := range []string{ep.AuthURL, ep.TokenURL} {
		eu, err := url.Parse(raw)
		if err != nil || raw == "" {
			return nil, &app.ProtocolError{Reason: "discovery_incomplete"}
		}
		if err := c.checkScheme(eu); err != nil {
			return nil, err
		}
	}
	c.mu.Lock()
	c.cache[issuer] = cached{p: p, fetched: time.Now()}
	c.mu.Unlock()
	return p, nil
}

// Discover reads the provider's discovery document and key set ("Check connection").
func (c *Client) Discover(ctx context.Context, issuer string) (app.Discovery, error) {
	p, err := c.provider(ctx, issuer, true)
	if err != nil {
		return app.Discovery{}, err
	}
	var meta struct {
		JWKSURI    string   `json:"jwks_uri"`
		Challenges []string `json:"code_challenge_methods_supported"`
	}
	if err := p.Claims(&meta); err != nil || meta.JWKSURI == "" {
		return app.Discovery{}, &app.ProtocolError{Reason: "discovery_incomplete"}
	}
	keys, err := c.countKeys(ctx, meta.JWKSURI)
	if err != nil {
		return app.Discovery{}, err
	}
	d := app.Discovery{
		Issuer: issuer, AuthorizationEndpoint: p.Endpoint().AuthURL, TokenEndpoint: p.Endpoint().TokenURL, KeyCount: keys,
	}
	for _, m := range meta.Challenges {
		if m == "S256" {
			d.SupportsPKCE = true
		}
	}
	return d, nil
}

func (c *Client) countKeys(ctx context.Context, jwksURI string) (int, error) {
	u, err := url.Parse(jwksURI)
	if err != nil {
		return 0, &app.ProtocolError{Reason: "discovery_incomplete"}
	}
	if err := c.checkScheme(u); err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, jwksURI, nil)
	if err != nil {
		return 0, &app.ProtocolError{Reason: "discovery_incomplete"}
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, classify(err, "keys_unavailable")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 500 {
		return 0, app.ErrProviderUnavailable
	}
	if resp.StatusCode != http.StatusOK {
		return 0, &app.ProtocolError{Reason: "keys_unavailable"}
	}
	var set struct {
		Keys []json.RawMessage `json:"keys"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&set); err != nil || len(set.Keys) == 0 {
		return 0, &app.ProtocolError{Reason: "keys_unavailable"}
	}
	return len(set.Keys), nil
}

func (c *Client) config(p *gooidc.Provider, pc app.ProviderConfig) *oauth2.Config {
	return &oauth2.Config{
		ClientID: pc.ClientID, ClientSecret: pc.ClientSecret, Endpoint: p.Endpoint(),
		RedirectURL: pc.RedirectURL, Scopes: pc.Scopes,
	}
}

// AuthURL builds the authorization URL with state, nonce and the PKCE S256 challenge.
func (c *Client) AuthURL(ctx context.Context, pc app.ProviderConfig, state, nonce, verifier string) (string, error) {
	p, err := c.provider(ctx, pc.Issuer, false)
	if err != nil {
		return "", err
	}
	opts := []oauth2.AuthCodeOption{gooidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)}
	if pc.HostedDomain != "" {
		opts = append(opts, oauth2.SetAuthURLParam("hd", pc.HostedDomain))
	}
	return c.config(p, pc).AuthCodeURL(state, opts...), nil
}

// Exchange trades the code for tokens and validates the ID token.
func (c *Client) Exchange(ctx context.Context, pc app.ProviderConfig, code, verifier string) (app.Claims, error) {
	p, err := c.provider(ctx, pc.Issuer, false)
	if err != nil {
		return app.Claims{}, err
	}
	hctx := c.ctx(ctx)
	tok, err := c.config(p, pc).Exchange(hctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		var re *oauth2.RetrieveError
		if errors.As(err, &re) {
			if re.Response != nil && re.Response.StatusCode >= 500 {
				return app.Claims{}, app.ErrProviderUnavailable
			}
			return app.Claims{}, &app.ProtocolError{Reason: "token_rejected"}
		}
		return app.Claims{}, classify(err, "token_rejected")
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok || raw == "" {
		return app.Claims{}, &app.ProtocolError{Reason: "missing_id_token"}
	}
	idt, err := p.Verifier(&gooidc.Config{ClientID: pc.ClientID}).Verify(hctx, raw)
	if err != nil {
		return app.Claims{}, classify(err, "invalid_id_token")
	}
	var m map[string]any
	if err := idt.Claims(&m); err != nil {
		return app.Claims{}, &app.ProtocolError{Reason: "invalid_id_token"}
	}
	cl := ClaimsFrom(m, pc.GroupsClaim)
	cl.Subject = idt.Subject
	if cl.Email == "" && p.UserInfoEndpoint() != "" {
		if ui, err := p.UserInfo(hctx, oauth2.StaticTokenSource(tok)); err == nil && ui.Subject == idt.Subject {
			var um map[string]any
			if ui.Claims(&um) == nil {
				extra := ClaimsFrom(um, pc.GroupsClaim)
				cl.Email, cl.EmailVerified = extra.Email, extra.EmailVerified
				if cl.Name == "" {
					cl.Name = extra.Name
				}
				if len(cl.Groups) == 0 {
					cl.Groups = extra.Groups
				}
			}
		}
	}
	return cl, nil
}

// ClaimsFrom reads the claims the module uses from a decoded token or userinfo.
func ClaimsFrom(m map[string]any, groupsClaim string) app.Claims {
	str := func(k string) string {
		s, _ := m[k].(string)
		return strings.TrimSpace(s)
	}
	cl := app.Claims{
		Email: str("email"), Name: str("name"), HostedDomain: str("hd"), Locale: str("locale"), Nonce: str("nonce"),
	}
	switch v := m["email_verified"].(type) {
	case bool:
		cl.EmailVerified = &v
	case string:
		b := strings.EqualFold(v, "true")
		cl.EmailVerified = &b
	}
	if groupsClaim != "" {
		switch g := m[groupsClaim].(type) {
		case []any:
			for _, x := range g {
				if s, ok := x.(string); ok && s != "" {
					cl.Groups = append(cl.Groups, s)
				}
			}
		case string:
			if g != "" {
				cl.Groups = []string{g}
			}
		}
	}
	return cl
}

// classify maps transport failures to the port's errors.
func classify(err error, reason string) error {
	if errors.Is(err, errBlocked) {
		return app.ErrBlockedAddress
	}
	var pe *app.ProtocolError
	if errors.As(err, &pe) {
		return pe
	}
	var ne net.Error
	if errors.As(err, &ne) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("%w: %s", app.ErrProviderUnavailable, reason)
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		return fmt.Errorf("%w: %s", app.ErrProviderUnavailable, reason)
	}
	if strings.HasPrefix(err.Error(), "5") { // discovery "503 Service Unavailable: ..."
		return app.ErrProviderUnavailable
	}
	return &app.ProtocolError{Reason: reason}
}
