// Package ssotest is a fake OpenID Connect provider for tests and local trials (spec 0022
// §11). It serves discovery, a key set, an authorization endpoint (a page to pick a user,
// or the fake_user parameter for tests), a token endpoint with PKCE S256 and a userinfo
// endpoint, and signs ID tokens with an RSA key made at start. Never point production at
// it.
package ssotest

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// Default client credentials of the fake.
const (
	ClientID     = "omni-dev"
	ClientSecret = "omni-dev-secret" //nolint:gosec // the fake's public test secret
)

// User is an account of the fake provider.
type User struct {
	Subject       string   `json:"sub"`
	Email         string   `json:"email"`
	EmailVerified bool     `json:"email_verified"`
	Name          string   `json:"name"`
	Locale        string   `json:"locale,omitempty"`
	HostedDomain  string   `json:"hd,omitempty"`
	Groups        []string `json:"groups,omitempty"`
}

// Tamper changes the next ID token the token endpoint issues, to test validation.
type Tamper struct {
	Nonce    string        // replaces the nonce
	Audience string        // replaces the audience
	Expired  bool          // already expired
	OtherKey bool          // signed with a key that is not in the key set
	Lifetime time.Duration // 0 = 5 minutes
}

// Provider is the fake. It is an http.Handler; set the issuer (the URL it is served at)
// before the first request.
type Provider struct {
	mu        sync.Mutex
	issuer    string
	clientID  string
	secret    string
	users     []User
	key       *rsa.PrivateKey
	keyID     string
	oldKeys   []jose.JSONWebKey
	codes     map[string]grant
	tokens    map[string]User
	tamper    *Tamper
	failToken bool
	mux       *http.ServeMux
}

type grant struct {
	user      User
	clientID  string
	redirect  string
	nonce     string
	challenge string
	expires   time.Time
}

// New returns a fake with the default client credentials and users.
func New(users ...User) *Provider {
	p := &Provider{
		clientID: ClientID, secret: ClientSecret, users: users,
		codes: map[string]grant{}, tokens: map[string]User{},
	}
	p.rotate()
	m := http.NewServeMux()
	m.HandleFunc("GET /.well-known/openid-configuration", p.discovery)
	m.HandleFunc("GET /jwks", p.jwks)
	m.HandleFunc("GET /authorize", p.authorize)
	m.HandleFunc("POST /authorize", p.authorize)
	m.HandleFunc("POST /token", p.token)
	m.HandleFunc("GET /userinfo", p.userinfo)
	p.mux = m
	return p
}

// SetIssuer sets the issuer, the URL the provider is served at (no trailing slash).
func (p *Provider) SetIssuer(issuer string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.issuer = strings.TrimRight(issuer, "/")
}

// Issuer returns the issuer.
func (p *Provider) Issuer() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.issuer
}

// AddUser adds or replaces (by subject) an account.
func (p *Provider) AddUser(u User) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.users {
		if p.users[i].Subject == u.Subject {
			p.users[i] = u
			return
		}
	}
	p.users = append(p.users, u)
}

// Users returns the accounts.
func (p *Provider) Users() []User {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]User(nil), p.users...)
}

// RotateKeys replaces the signing key; the old one stays in the key set when keepOld.
func (p *Provider) RotateKeys(keepOld bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if keepOld {
		p.oldKeys = append(p.oldKeys, p.publicJWK())
	} else {
		p.oldKeys = nil
	}
	p.rotate()
}

// TamperNext changes the next ID token.
func (p *Provider) TamperNext(t Tamper) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tamper = &t
}

// FailTokens makes the token endpoint answer 503 until called with false.
func (p *Provider) FailTokens(fail bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.failToken = fail
}

func (p *Provider) rotate() {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	p.key, p.keyID = k, randHex(8)
}

func (p *Provider) publicJWK() jose.JSONWebKey {
	return jose.JSONWebKey{Key: &p.key.PublicKey, KeyID: p.keyID, Algorithm: string(jose.RS256), Use: "sig"}
}

// ServeHTTP implements http.Handler.
func (p *Provider) ServeHTTP(w http.ResponseWriter, r *http.Request) { p.mux.ServeHTTP(w, r) }

func (p *Provider) discovery(w http.ResponseWriter, _ *http.Request) {
	iss := p.Issuer()
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                iss,
		"authorization_endpoint":                iss + "/authorize",
		"token_endpoint":                        iss + "/token",
		"userinfo_endpoint":                     iss + "/userinfo",
		"jwks_uri":                              iss + "/jwks",
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"scopes_supported":                      []string{"openid", "email", "profile"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_basic", "client_secret_post"},
	})
}

func (p *Provider) jwks(w http.ResponseWriter, _ *http.Request) {
	p.mu.Lock()
	keys := append([]jose.JSONWebKey{p.publicJWK()}, p.oldKeys...)
	p.mu.Unlock()
	writeJSON(w, http.StatusOK, jose.JSONWebKeySet{Keys: keys})
}

var pickPage = template.Must(template.New("pick").Parse(`<!doctype html>
<html lang="es"><head><meta charset="utf-8"><title>Proveedor OIDC falso</title>
<style>body{font-family:system-ui,sans-serif;max-width:32rem;margin:3rem auto;color:#18181b}
button{display:block;width:100%;text-align:left;padding:.75rem 1rem;margin:.5rem 0;border:1px solid #e4e4e7;border-radius:.5rem;background:#fff;cursor:pointer}
button:hover{background:#f4f4f5}small{color:#71717a}</style></head>
<body><h1>Proveedor OIDC falso</h1><p>Elige con qué cuenta entrar. Solo para pruebas locales.</p>
<form method="post">{{range $k, $v := .Query}}{{range $v}}<input type="hidden" name="{{$k}}" value="{{.}}">{{end}}{{end}}
{{range .Users}}<button name="fake_user" value="{{.Subject}}" data-testid="fake-user-{{.Subject}}">{{.Name}}<br><small>{{.Email}}{{if not .EmailVerified}} (correo sin verificar){{end}}{{if .Groups}} · grupos: {{range $i, $g := .Groups}}{{if $i}}, {{end}}{{$g}}{{end}}{{end}}</small></button>{{end}}
<button name="error" value="access_denied" data-testid="fake-deny">Cancelar el inicio de sesión</button>
</form></body></html>`))

func (p *Provider) authorize(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	q := r.Form
	redirect := q.Get("redirect_uri")
	ru, err := url.Parse(redirect)
	if err != nil || redirect == "" || (ru.Scheme != "http" && ru.Scheme != "https") {
		http.Error(w, "redirect_uri is missing or not http(s)", http.StatusBadRequest)
		return
	}
	if q.Get("client_id") != p.clientID {
		http.Error(w, "unknown client_id", http.StatusBadRequest)
		return
	}
	back := func(params url.Values) {
		params.Set("state", q.Get("state"))
		u := *ru
		u.RawQuery = params.Encode()
		http.Redirect(w, r, u.String(), http.StatusFound) //nolint:gosec // a test-only fake: it returns to the redirect_uri it was given, as a provider does with a registered one
	}
	if e := q.Get("error"); e != "" {
		back(url.Values{"error": {e}, "error_description": {"the user cancelled"}})
		return
	}
	if q.Get("response_type") != "code" || !strings.Contains(" "+q.Get("scope")+" ", " openid ") {
		back(url.Values{"error": {"invalid_request"}})
		return
	}
	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
		back(url.Values{"error": {"invalid_request"}, "error_description": {"PKCE S256 is required"}})
		return
	}
	pick := q.Get("fake_user")
	if pick == "" {
		rest := url.Values{}
		for k, v := range q {
			if k != "fake_user" {
				rest[k] = v
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = pickPage.Execute(w, map[string]any{"Query": rest, "Users": p.Users()})
		return
	}
	var user *User
	for _, u := range p.Users() {
		if u.Subject == pick || strings.EqualFold(u.Email, pick) {
			user = &u
			break
		}
	}
	if user == nil {
		http.Error(w, "unknown fake_user", http.StatusBadRequest)
		return
	}
	code := randHex(16)
	p.mu.Lock()
	p.codes[code] = grant{
		user: *user, clientID: p.clientID, redirect: redirect, nonce: q.Get("nonce"),
		challenge: q.Get("code_challenge"), expires: time.Now().Add(time.Minute),
	}
	p.mu.Unlock()
	back(url.Values{"code": {code}})
}

func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		tokenError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	p.mu.Lock()
	fail := p.failToken
	p.mu.Unlock()
	if fail {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	id, secret, ok := r.BasicAuth()
	if ok {
		id, _ = url.QueryUnescape(id)
		secret, _ = url.QueryUnescape(secret)
	} else {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	if id != p.clientID || subtle.ConstantTimeCompare([]byte(secret), []byte(p.secret)) != 1 {
		tokenError(w, http.StatusUnauthorized, "invalid_client")
		return
	}
	if r.PostForm.Get("grant_type") != "authorization_code" {
		tokenError(w, http.StatusBadRequest, "unsupported_grant_type")
		return
	}
	code := r.PostForm.Get("code")
	p.mu.Lock()
	g, found := p.codes[code]
	delete(p.codes, code) // a code works once
	tamper := p.tamper
	p.tamper = nil
	p.mu.Unlock()
	if !found || time.Now().After(g.expires) || g.redirect != r.PostForm.Get("redirect_uri") {
		tokenError(w, http.StatusBadRequest, "invalid_grant")
		return
	}
	sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	if base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge {
		tokenError(w, http.StatusBadRequest, "invalid_grant")
		return
	}
	idToken, err := p.sign(g, tamper)
	if err != nil {
		http.Error(w, "sign: "+err.Error(), http.StatusInternalServerError)
		return
	}
	access := randHex(16)
	p.mu.Lock()
	p.tokens[access] = g.user
	p.mu.Unlock()
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": access, "token_type": "Bearer", "expires_in": 300, "id_token": idToken,
	})
}

func (p *Provider) sign(g grant, t *Tamper) (string, error) {
	now := time.Now()
	life := 5 * time.Minute
	nonce, aud := g.nonce, g.clientID
	p.mu.Lock()
	key, kid, iss := p.key, p.keyID, p.issuer
	p.mu.Unlock()
	if t != nil {
		if t.Nonce != "" {
			nonce = t.Nonce
		}
		if t.Audience != "" {
			aud = t.Audience
		}
		if t.Lifetime > 0 {
			life = t.Lifetime
		}
		if t.Expired {
			now = now.Add(-time.Hour)
		}
		if t.OtherKey {
			k, err := rsa.GenerateKey(rand.Reader, 2048)
			if err != nil {
				return "", err
			}
			key = k // same kid, so the verifier finds a key and the signature fails
		}
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", kid))
	if err != nil {
		return "", err
	}
	claims := map[string]any{
		"iss": iss, "sub": g.user.Subject, "aud": aud, "iat": now.Unix(), "exp": now.Add(life).Unix(),
		"nonce": nonce, "email": g.user.Email, "email_verified": g.user.EmailVerified, "name": g.user.Name,
	}
	if g.user.Locale != "" {
		claims["locale"] = g.user.Locale
	}
	if g.user.HostedDomain != "" {
		claims["hd"] = g.user.HostedDomain
	}
	if len(g.user.Groups) > 0 {
		claims["groups"] = g.user.Groups
	}
	return jwt.Signed(signer).Claims(claims).Serialize()
}

func (p *Provider) userinfo(w http.ResponseWriter, r *http.Request) {
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	p.mu.Lock()
	u, found := p.tokens[tok]
	p.mu.Unlock()
	if !ok || !found {
		w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func tokenError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("ssotest: random: %v", err))
	}
	return hex.EncodeToString(b)
}
