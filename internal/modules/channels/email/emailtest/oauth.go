package emailtest

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// OAuth is a fake Google and Microsoft for spec 0044: an authorization page with Allow
// and Cancel, a token endpoint that checks PKCE and the client, and renewals. The access
// tokens it gives are the only ones the mail server accepts with XOAUTH2.
type OAuth struct {
	mail *Server
	// ClientID and ClientSecret are the only client accepted.
	ClientID, ClientSecret string

	mu       sync.Mutex
	codes    map[string]grant
	refresh  map[string]string // refresh token → provider
	expires  time.Duration
	renewals int
}

type grant struct {
	provider, challenge, redirect string
	at                            time.Time
}

// NewOAuth serves the fake OAuth provider for mail's account.
func NewOAuth(mail *Server, clientID, clientSecret string) *OAuth {
	return &OAuth{mail: mail, ClientID: clientID, ClientSecret: clientSecret,
		codes: map[string]grant{}, refresh: map[string]string{}, expires: time.Hour}
}

// Handler serves /oauth/{provider}/authorize and /oauth/{provider}/token.
func (o *OAuth) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /oauth/{provider}/authorize", o.authorize)
	mux.HandleFunc("GET /oauth/{provider}/allow", o.allow)
	mux.HandleFunc("POST /oauth/{provider}/token", o.token)
	return mux
}

// SetExpiry is how long the next access tokens last.
func (o *OAuth) SetExpiry(d time.Duration) {
	o.mu.Lock()
	o.expires = d
	o.mu.Unlock()
}

// Revoke forgets every refresh token and access token: the account's owner removed omni.
func (o *OAuth) Revoke() {
	o.mu.Lock()
	o.refresh = map[string]string{}
	o.mu.Unlock()
	o.mail.RefuseTokens()
}

// Renewals counts the refresh grants answered.
func (o *OAuth) Renewals() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.renewals
}

func random() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func validProvider(p string) bool { return p == "google" || p == "microsoft" }

func (o *OAuth) authorize(w http.ResponseWriter, r *http.Request) {
	p, q := r.PathValue("provider"), r.URL.Query()
	if !validProvider(p) || q.Get("client_id") != o.ClientID || q.Get("code_challenge_method") != "S256" ||
		q.Get("code_challenge") == "" || q.Get("redirect_uri") == "" {
		http.Error(w, "bad authorization request", http.StatusBadRequest)
		return
	}
	allow := url.URL{Path: "/oauth/" + p + "/allow", RawQuery: q.Encode()}
	cancel, _ := url.Parse(q.Get("redirect_uri"))
	cq := cancel.Query()
	cq.Set("error", "access_denied")
	cq.Set("state", q.Get("state"))
	cancel.RawQuery = cq.Encode()
	name := map[string]string{"google": "Google", "microsoft": "Microsoft"}[p]
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = fmt.Fprintf(w, `<!doctype html><html lang="es"><meta charset="utf-8"><title>%[1]s falso</title>
<body style="font-family:sans-serif;max-width:32rem;margin:4rem auto">
<h1>%[1]s falso</h1><p>omni quiere leer y enviar el correo de <b>%[2]s</b>.</p>
<p><a href="%[3]s">Permitir</a> · <a href="%[4]s">Cancelar</a></p></body></html>`,
		name, html.EscapeString(o.mail.Username), html.EscapeString(allow.String()), html.EscapeString(cancel.String()))
}

func (o *OAuth) allow(w http.ResponseWriter, r *http.Request) {
	p, q := r.PathValue("provider"), r.URL.Query()
	back, err := url.Parse(q.Get("redirect_uri"))
	if !validProvider(p) || err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	code := random()
	o.mu.Lock()
	o.codes[code] = grant{provider: p, challenge: q.Get("code_challenge"), redirect: q.Get("redirect_uri"), at: time.Now()}
	o.mu.Unlock()
	bq := back.Query()
	bq.Set("code", code)
	bq.Set("state", q.Get("state"))
	back.RawQuery = bq.Encode()
	http.Redirect(w, r, back.String(), http.StatusFound) //nolint:gosec // a fake provider sends the browser to the redirect_uri it was given
}

func (o *OAuth) fail(w http.ResponseWriter, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}

func (o *OAuth) token(w http.ResponseWriter, r *http.Request) {
	p := r.PathValue("provider")
	if err := r.ParseForm(); err != nil || !validProvider(p) {
		o.fail(w, "invalid_request")
		return
	}
	id, secret, ok := r.BasicAuth()
	if !ok {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	if id != o.ClientID || secret != o.ClientSecret {
		o.fail(w, "invalid_client")
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	var refresh string
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		g, ok := o.codes[r.PostForm.Get("code")]
		delete(o.codes, r.PostForm.Get("code"))
		sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		if !ok || g.provider != p || g.redirect != r.PostForm.Get("redirect_uri") || time.Since(g.at) > 5*time.Minute ||
			base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge {
			o.fail(w, "invalid_grant")
			return
		}
		refresh = random()
		o.refresh[refresh] = p
	case "refresh_token":
		old := r.PostForm.Get("refresh_token")
		if o.refresh[old] != p {
			o.fail(w, "invalid_grant")
			return
		}
		o.renewals++
		if p == "microsoft" {
			// Microsoft rotates the refresh token; the old one keeps working for a while.
			refresh = random()
			o.refresh[refresh] = p
		}
	default:
		o.fail(w, "unsupported_grant_type")
		return
	}
	access := random()
	o.mail.AcceptToken(access)
	out := map[string]any{"access_token": access, "token_type": "Bearer", "expires_in": int(o.expires.Seconds())}
	if refresh != "" {
		out["refresh_token"] = refresh
	}
	if r.PostForm.Get("grant_type") == "authorization_code" {
		out["id_token"] = o.idToken(p)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// idToken is an unsigned id_token with the account's address.
func (o *OAuth) idToken(provider string) string {
	c := map[string]any{"iss": "fake-" + provider, "sub": "fake-user", "aud": o.ClientID, "name": "Soporte",
		"exp": time.Now().Add(time.Hour).Unix(), "email": o.mail.Username}
	if provider == "google" {
		c["email_verified"] = true
	} else {
		c["preferred_username"] = strings.ToLower(o.mail.Username)
	}
	enc := func(v any) string {
		b, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(b)
	}
	return enc(map[string]string{"alg": "none", "typ": "JWT"}) + "." + enc(c) + "."
}
