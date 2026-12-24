// Package oauth connects mailboxes with Google and Microsoft (spec 0044): the authorization
// URL with PKCE, the exchange of the code for tokens and their renewal. It never stores
// anything; the caller seals the tokens with the connection's credentials.
package oauth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"github.com/Olmedo1996/omni/internal/modules/channels/email"
)

// Errors of Exchange and Refresh.
var (
	// ErrRevoked: the provider refused the refresh token (invalid_grant): the person must
	// connect again.
	ErrRevoked = errors.New("oauth: the provider refused the grant")
	// ErrNoRefresh: the provider gave no refresh token.
	ErrNoRefresh = errors.New("oauth: no refresh token")
	// ErrNoEmail: the id_token has no (verified) address.
	ErrNoEmail = errors.New("oauth: no verified address")
)

// RequestTimeout bounds each call to the provider.
const RequestTimeout = 15 * time.Second

// Provider is one OAuth provider of mailboxes.
type Provider struct {
	Name         string // email.AuthGoogle or email.AuthMicrosoft
	ClientID     string
	ClientSecret string
	AuthURL      string
	TokenURL     string
	Scopes       []string
	// Params are extra parameters of the authorization URL.
	Params map[string]string
	// Mail are the provider's IMAP and SMTP servers.
	Mail email.OAuthServers
	// HTTP calls the token endpoint; nil uses a client with RequestTimeout.
	HTTP *http.Client
}

// Settings are the installation's OAuth apps (config, spec 0044 §7).
type Settings struct {
	GoogleClientID, GoogleClientSecret       string
	MicrosoftClientID, MicrosoftClientSecret string
	MicrosoftTenant                          string // "common" when empty
	// DevURL points both providers at the fake server (development only), and DevIMAP and
	// DevSMTP (host:port, no TLS) are then their mail servers.
	DevURL, DevIMAP, DevSMTP string
}

// Dev client of the fake server, used when DevURL is set and no client is configured.
const (
	DevClientID     = "omni-dev"
	DevClientSecret = "omni-dev-secret" //nolint:gosec // the fake server's client, accepted only with EMAIL_OAUTH_DEV_URL
)

// Providers are the configured providers, by name. A provider without a client id is not
// offered.
func Providers(s Settings) map[string]Provider {
	out := map[string]Provider{}
	tenant := s.MicrosoftTenant
	if tenant == "" {
		tenant = "common"
	}
	google := Provider{ //nolint:gosec // public endpoints, not credentials
		Name: email.AuthGoogle, ClientID: s.GoogleClientID, ClientSecret: s.GoogleClientSecret,
		AuthURL: "https://accounts.google.com/o/oauth2/v2/auth", TokenURL: "https://oauth2.googleapis.com/token",
		Scopes: []string{"openid", "email", "profile", "https://mail.google.com/"},
		Params: map[string]string{"access_type": "offline", "prompt": "consent"},
		Mail: email.OAuthServers{
			IMAP: email.Server{Host: "imap.gmail.com", Port: 993, Security: email.SecurityTLS},
			SMTP: email.Server{Host: "smtp.gmail.com", Port: 465, Security: email.SecurityTLS},
		},
	}
	microsoft := Provider{
		Name: email.AuthMicrosoft, ClientID: s.MicrosoftClientID, ClientSecret: s.MicrosoftClientSecret,
		AuthURL:  "https://login.microsoftonline.com/" + tenant + "/oauth2/v2.0/authorize",
		TokenURL: "https://login.microsoftonline.com/" + tenant + "/oauth2/v2.0/token",
		Scopes: []string{"openid", "email", "profile", "offline_access",
			"https://outlook.office.com/IMAP.AccessAsUser.All", "https://outlook.office.com/SMTP.Send"},
		Params: map[string]string{"prompt": "select_account"},
		Mail: email.OAuthServers{
			IMAP: email.Server{Host: "outlook.office365.com", Port: 993, Security: email.SecurityTLS},
			SMTP: email.Server{Host: "smtp.office365.com", Port: 587, Security: email.SecurityStartTLS},
		},
	}
	for _, p := range []Provider{google, microsoft} {
		if s.DevURL != "" {
			base := strings.TrimRight(s.DevURL, "/") + "/oauth/" + p.Name
			p.AuthURL, p.TokenURL = base+"/authorize", base+"/token"
			p.Mail = email.OAuthServers{IMAP: devServer(s.DevIMAP), SMTP: devServer(s.DevSMTP)}
			if p.ClientID == "" {
				p.ClientID, p.ClientSecret = DevClientID, DevClientSecret
			}
		}
		if p.ClientID != "" {
			out[p.Name] = p
		}
	}
	return out
}

func devServer(addr string) email.Server {
	host, port, _ := strings.Cut(addr, ":")
	n := 0
	_, _ = fmt.Sscanf(port, "%d", &n)
	return email.Server{Host: host, Port: n, Security: email.SecurityNone}
}

// Servers are the mail servers of each provider, for email.Provider.OAuth.
func Servers(ps map[string]Provider) map[string]email.OAuthServers {
	out := make(map[string]email.OAuthServers, len(ps))
	for name, p := range ps {
		out[name] = p.Mail
	}
	return out
}

func (p Provider) config(redirect string) *oauth2.Config {
	return &oauth2.Config{
		ClientID: p.ClientID, ClientSecret: p.ClientSecret, RedirectURL: redirect, Scopes: p.Scopes,
		Endpoint: oauth2.Endpoint{AuthURL: p.AuthURL, TokenURL: p.TokenURL, AuthStyle: oauth2.AuthStyleInParams},
	}
}

func (p Provider) ctx(ctx context.Context) context.Context {
	c := p.HTTP
	if c == nil {
		c = &http.Client{Timeout: RequestTimeout}
	}
	return context.WithValue(ctx, oauth2.HTTPClient, c)
}

// AuthCodeURL is where the person's browser goes to allow omni (PKCE S256 with verifier).
func (p Provider) AuthCodeURL(state, verifier, redirect, loginHint string) string {
	opts := []oauth2.AuthCodeOption{oauth2.S256ChallengeOption(verifier)}
	for k, v := range p.Params {
		opts = append(opts, oauth2.SetAuthURLParam(k, v))
	}
	if loginHint != "" {
		opts = append(opts, oauth2.SetAuthURLParam("login_hint", loginHint))
	}
	return p.config(redirect).AuthCodeURL(state, opts...)
}

// Grant is what the person allowed: the mailbox, its login and its tokens.
type Grant struct {
	Address string // the mailbox address, lower case
	Login   string // the IMAP and SMTP username
	Name    string // the person's name, if the provider gave it
	Token   Token
}

// Token is an access token, when it expires and the refresh token (empty after a renewal
// that did not rotate it).
type Token struct {
	Access  string
	Refresh string
	Expiry  time.Time
}

// Exchange trades the code for tokens and reads the address from the id_token. It uses
// the network and must not run inside a transaction.
func (p Provider) Exchange(ctx context.Context, code, verifier, redirect string) (Grant, error) {
	ctx, cancel := context.WithTimeout(ctx, RequestTimeout)
	defer cancel()
	t, err := p.config(redirect).Exchange(p.ctx(ctx), code, oauth2.VerifierOption(verifier))
	if err != nil {
		return Grant{}, fmt.Errorf("oauth: exchange: %w", classify(err))
	}
	if t.RefreshToken == "" {
		return Grant{}, ErrNoRefresh
	}
	raw, _ := t.Extra("id_token").(string)
	c, err := readClaims(raw)
	if err != nil {
		return Grant{}, err
	}
	g := Grant{Name: c.Name, Token: Token{Access: t.AccessToken, Refresh: t.RefreshToken, Expiry: t.Expiry}}
	switch p.Name {
	case email.AuthMicrosoft:
		// Exchange refuses an alias as the SASL user: it must be the account's UPN.
		g.Login = strings.TrimSpace(c.PreferredUsername)
		g.Address = strings.TrimSpace(c.Email)
		if g.Address == "" {
			g.Address = g.Login
		}
		if g.Login == "" {
			g.Login = g.Address
		}
	default:
		if !c.verified() {
			return Grant{}, ErrNoEmail
		}
		g.Address, g.Login = strings.TrimSpace(c.Email), strings.TrimSpace(c.Email)
	}
	g.Address = strings.ToLower(g.Address)
	if a, err := mail.ParseAddress(g.Address); err != nil || a.Address != g.Address || g.Login == "" {
		return Grant{}, ErrNoEmail
	}
	return g, nil
}

// Refresh renews the access token. It uses the network and must not run inside a
// transaction. ErrRevoked when the provider no longer accepts the refresh token.
func (p Provider) Refresh(ctx context.Context, refresh string) (Token, error) {
	ctx, cancel := context.WithTimeout(ctx, RequestTimeout)
	defer cancel()
	src := p.config("").TokenSource(p.ctx(ctx), &oauth2.Token{RefreshToken: refresh, Expiry: time.Unix(1, 0)})
	t, err := src.Token()
	if err != nil {
		return Token{}, fmt.Errorf("oauth: refresh: %w", classify(err))
	}
	out := Token{Access: t.AccessToken, Expiry: t.Expiry}
	if t.RefreshToken != refresh {
		out.Refresh = t.RefreshToken
	}
	return out, nil
}

func classify(err error) error {
	var re *oauth2.RetrieveError
	if errors.As(err, &re) && (re.ErrorCode == "invalid_grant" || re.ErrorCode == "unauthorized_client") {
		return ErrRevoked
	}
	return err
}

type claims struct {
	Email             string `json:"email"`
	EmailVerified     any    `json:"email_verified"`
	PreferredUsername string `json:"preferred_username"`
	Name              string `json:"name"`
}

// verified reads email_verified, a boolean (Google sends true, some providers "true").
func (c claims) verified() bool {
	switch v := c.EmailVerified.(type) {
	case bool:
		return v
	case string:
		return v == "true"
	}
	return false
}

// readClaims reads the payload of an id_token without checking its signature: the token
// came straight from the provider's token endpoint over TLS (OpenID Connect Core
// §3.1.3.7), and only the address is used.
func readClaims(raw string) (claims, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return claims{}, ErrNoEmail
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return claims{}, ErrNoEmail
	}
	var c claims
	if err := json.Unmarshal(b, &c); err != nil {
		return claims{}, ErrNoEmail
	}
	return c, nil
}
