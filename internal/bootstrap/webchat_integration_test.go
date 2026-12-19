//go:build integration

package bootstrap_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

// The site that embeds the widget in these tests.
const wcSite = "https://shop.example.com"

type wcSettings struct {
	Version        int      `json:"version"`
	Color          string   `json:"color"`
	WelcomeTitle   string   `json:"welcome_title"`
	WelcomeTagline string   `json:"welcome_tagline"`
	ReplyTime      string   `json:"reply_time"`
	Position       string   `json:"position"`
	Locale         string   `json:"locale"`
	PrechatEnabled bool     `json:"prechat_enabled"`
	PrechatMessage string   `json:"prechat_message"`
	PrechatName    string   `json:"prechat_name"`
	PrechatEmail   string   `json:"prechat_email"`
	PrechatPhone   string   `json:"prechat_phone"`
	EmailCollect   bool     `json:"email_collect"`
	EndConv        bool     `json:"end_conversation"`
	AllowedDomains []string `json:"allowed_domains"`
	HMACRequired   bool     `json:"hmac_required"`
	AllowFiles     bool     `json:"allow_attachments"`
}

type wcInstall struct {
	Key               string     `json:"key"`
	WidgetURL         string     `json:"widget_url"`
	Script            string     `json:"script"`
	HMACSecret        string     `json:"hmac_secret"`
	HMACPreviousUntil *time.Time `json:"hmac_previous_until"`
}

type wcSession struct {
	Token     *string `json:"token"`
	WidgetURL string  `json:"widget_url"`
	Config    struct {
		InboxName    string `json:"inbox_name"`
		WelcomeTitle string `json:"welcome_title"`
		HMACRequired bool   `json:"hmac_required"`
	} `json:"config"`
	Visitor wcVisitor `json:"visitor"`
}

type wcVisitor struct {
	ID              string `json:"id"`
	Verified        bool   `json:"verified"`
	HasName         bool   `json:"has_name"`
	HasEmail        bool   `json:"has_email"`
	HasConversation bool   `json:"has_conversation"`
}

type wcMessage struct {
	ID   string `json:"id"`
	Seq  int64  `json:"seq"`
	From string `json:"from"`
	Body string `json:"body"`
}

type wcSent struct {
	Message        *wcMessage `json:"message"`
	ConversationID *string    `json:"conversation_id"`
}

type wcThread struct {
	Conversation *struct {
		ID       string `json:"id"`
		Resolved bool   `json:"resolved"`
	} `json:"conversation"`
	Messages []wcMessage `json:"messages"`
	SeenSeq  int64       `json:"seen_seq"`
}

// wcWorld is one company with a web chat inbox, its admin and the widget's key.
type wcWorld struct {
	t       *testing.T
	e       *testkit.Env
	admin   *testkit.Client
	tenant  uuid.UUID
	inbox   string
	install wcInstall
}

func newWebchat(t *testing.T, e *testkit.Env, name, admin string) *wcWorld {
	t.Helper()
	tenant := e.Company(name, nil)
	c := e.Login(mustUser(e, admin, tenant, "admin"))
	c.Activate(tenant)
	created := testkit.Decode[struct {
		ID string `json:"id"`
	}](t, c.Do(http.MethodPost, "/api/v1/inboxes",
		`{"provider":"webchat","name":"Web `+name+`","config":{"website_url":"`+wcSite+`"},"credentials":{}}`), http.StatusCreated)
	w := &wcWorld{t: t, e: e, admin: c, tenant: tenant, inbox: created.ID}
	w.install = testkit.Decode[wcInstall](t, c.Do(http.MethodGet, w.panel("/install"), ""), http.StatusOK)
	return w
}

func (w *wcWorld) panel(suffix string) string {
	return "/api/v1/inboxes/" + w.inbox + "/webchat" + suffix
}

func (w *wcWorld) settings() wcSettings {
	w.t.Helper()
	return testkit.Decode[wcSettings](w.t, w.admin.Do(http.MethodGet, w.panel(""), ""), http.StatusOK)
}

func (w *wcWorld) save(change func(*wcSettings)) wcSettings {
	w.t.Helper()
	s := w.settings()
	change(&s)
	b, err := json.Marshal(s)
	require.NoError(w.t, err)
	return testkit.Decode[wcSettings](w.t, w.admin.Do(http.MethodPut, w.panel(""), string(b)), http.StatusOK)
}

// call makes a request as a browser would: origin is the page that sends it, key the
// widget's public key and token the visitor's, when set.
func wcCall(h http.Handler, method, path, origin, key, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 Chrome/131.0 Safari/537.36")
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if key != "" {
		req.Header.Set("X-Omni-Widget", key)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// visitor is one browser with the widget open on the site.
type visitor struct {
	t     *testing.T
	h     http.Handler
	key   string
	token string
}

func (w *wcWorld) visitor() *visitor {
	w.t.Helper()
	s := testkit.Decode[wcSession](w.t, wcCall(w.e.Handler, http.MethodPost, "/widget/v1/session", wcSite, w.install.Key, "",
		`{"page_url":"`+wcSite+`/pricing","locale":"es"}`), http.StatusOK)
	require.NotNil(w.t, s.Token, "a new visitor gets a token")
	return &visitor{t: w.t, h: w.e.Handler, key: w.install.Key, token: *s.Token}
}

func (v *visitor) do(method, path, body string) *httptest.ResponseRecorder {
	return wcCall(v.h, method, path, testkit.WidgetOrigin, v.key, v.token, body)
}

func (v *visitor) send(id uuid.UUID, body string) wcSent {
	v.t.Helper()
	b, err := json.Marshal(map[string]string{"client_message_id": id.String(), "body": body, "page_url": wcSite + "/pricing"})
	require.NoError(v.t, err)
	return testkit.Decode[wcSent](v.t, v.do(http.MethodPost, "/widget/v1/messages", string(b)), http.StatusCreated)
}

func (v *visitor) thread() wcThread {
	v.t.Helper()
	return testkit.Decode[wcThread](v.t, v.do(http.MethodGet, "/widget/v1/conversation", ""), http.StatusOK)
}

func (v *visitor) dial(srv *httptest.Server) *websocket.Conn {
	v.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	h := http.Header{}
	h.Set("Origin", testkit.WidgetOrigin)
	c, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/widget/v1/ws?key="+v.key,
		&websocket.DialOptions{HTTPHeader: h, Subprotocols: []string{"omni.widget.v1", "omni.token." + v.token}})
	closeBody(resp)
	require.NoError(v.t, err)
	v.t.Cleanup(func() { _ = c.CloseNow() })
	return c
}

// sign is what the site's server computes for identify: HMAC-SHA256 in hex.
func sign(secret, identifier string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(identifier))
	return hex.EncodeToString(m.Sum(nil))
}

// Spec 0028 end to end: the admin sets the widget up, a visitor talks to an agent and
// the company's conversation shows only what the visitor may see.
func TestWebchat_PanelAndVisitorFlow(t *testing.T) {
	e := testkit.New(t)
	e.WithWorker()
	w := newWebchat(t, e, "Acme", "admin@acme.example.com")

	// Settings start at their defaults (version 0) and change with optimistic locking.
	s := w.settings()
	require.Equal(t, 0, s.Version)
	saved := w.save(func(s *wcSettings) { s.AllowedDomains = []string{"shop.example.com"}; s.WelcomeTitle = "Hola" })
	require.Equal(t, 1, saved.Version)
	stale := s
	stale.WelcomeTitle = "late"
	b, _ := json.Marshal(stale)
	require.Equal(t, "version_conflict", testkit.Code(t, w.admin.Do(http.MethodPut, w.panel(""), string(b)), http.StatusConflict))

	// The install snippet carries the key and the widget's script.
	require.NotEmpty(t, w.install.Key)
	require.Equal(t, testkit.WidgetOrigin, w.install.WidgetURL)
	require.Contains(t, w.install.Script, w.install.Key)
	require.Contains(t, w.install.Script, `"`+testkit.WidgetOrigin+`"`)
	require.Contains(t, w.install.Script, `"/widget/sdk.js"`)
	require.Nil(t, w.install.HMACPreviousUntil)

	// A visitor opens the widget on the site and writes; the same message twice is one.
	v := w.visitor()
	srv := httptest.NewServer(e.Handler)
	t.Cleanup(srv.Close)
	first := uuid.New()
	sent := v.send(first, "Hola, ¿tienen envío?")
	// The socket opens once the visitor has a contact, that is after its first message.
	ws := v.dial(srv)
	require.NotNil(t, sent.ConversationID)
	again := v.send(first, "Hola, ¿tienen envío?")
	require.Equal(t, sent.Message.ID, again.Message.ID, "the same client_message_id is the same message")
	conv := *sent.ConversationID

	// The agent sees it in the inbox, writes a note and a reply, and types.
	waitFor(t, "the conversation in the inbox", func() bool {
		rec := w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv, "")
		return rec.Code == http.StatusOK
	})
	// The detail says the channel shows typing, and that the visitor is connected, with the
	// page it wrote from and its browser family only.
	var detail wcDetail
	waitFor(t, "the visitor connected in the detail", func() bool {
		detail = testkit.Decode[wcDetail](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv, ""), http.StatusOK)
		return detail.Visitor != nil && detail.Visitor.Online
	})
	require.True(t, detail.Channel.Typing)
	require.Equal(t, wcSite+"/pricing", detail.Visitor.PageURL)
	require.Equal(t, "Chrome, Linux", detail.Visitor.Browser)
	note := w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages",
		`{"kind":"note","body":"cliente nuevo","client_message_id":"`+uuid.NewString()+`"}`)
	require.Equal(t, http.StatusCreated, note.Code, note.Body.String())
	reply := w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/messages",
		`{"kind":"message","body":"Sí, a todo el país","client_message_id":"`+uuid.NewString()+`"}`)
	require.Equal(t, http.StatusCreated, reply.Code, reply.Body.String())
	typing := w.admin.Do(http.MethodPost, "/api/v1/conversations/"+conv+"/typing", `{"typing":true}`)
	require.Equal(t, http.StatusNoContent, typing.Code, typing.Body.String())

	var th wcThread
	waitFor(t, "the reply in the widget", func() bool {
		th = v.thread()
		return len(th.Messages) == 2
	})
	require.Equal(t, conv, th.Conversation.ID)
	require.Equal(t, "visitor", th.Messages[0].From)
	require.Equal(t, "agent", th.Messages[1].From)
	require.Equal(t, "Sí, a todo el país", th.Messages[1].Body)
	for _, m := range th.Messages {
		require.NotEqual(t, "cliente nuevo", m.Body, "a note never reaches the visitor")
	}

	// The visitor's socket heard the reply and the agent typing, never the note.
	var frames []string
	for range 6 {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_, raw, err := ws.Read(ctx)
		cancel()
		if err != nil {
			break
		}
		require.NotContains(t, string(raw), "tenant_id")
		require.NotContains(t, string(raw), "inbox_id")
		require.NotContains(t, string(raw), "cliente nuevo")
		frames = append(frames, string(raw))
		if strings.Contains(string(raw), `"typing":true`) {
			break
		}
	}
	require.NotEmpty(t, frames)
	require.Contains(t, strings.Join(frames, "\n"), `"actor":"agent"`, "the visitor hears the agent typing")

	// Prechat details, seen, typing and identify.
	vs := testkit.Decode[wcVisitor](t, v.do(http.MethodPatch, "/widget/v1/contact",
		`{"name":"Ana","email":"ana@example.com","prechat":true}`), http.StatusOK)
	require.True(t, vs.HasName)
	require.True(t, vs.HasEmail)
	require.False(t, vs.Verified)
	require.Equal(t, http.StatusNoContent, v.do(http.MethodPost, "/widget/v1/seen",
		`{"seq":`+itoa(int(th.Messages[1].Seq))+`}`).Code)
	require.Equal(t, th.Messages[1].Seq, v.thread().SeenSeq)
	require.Equal(t, http.StatusNoContent, v.do(http.MethodPost, "/widget/v1/typing", `{"typing":true}`).Code)

	bad := v.do(http.MethodPost, "/widget/v1/identify", `{"identifier":"user-42","identifier_hash":"00"}`)
	require.Equal(t, "identity_required", testkit.Code(t, bad, http.StatusUnauthorized))
	ok := testkit.Decode[wcVisitor](t, v.do(http.MethodPost, "/widget/v1/identify",
		`{"identifier":"user-42","identifier_hash":"`+sign(w.install.HMACSecret, "user-42")+`","name":"Ana"}`), http.StatusOK)
	require.True(t, ok.Verified)

	// Rotating the secret keeps the old one working for a day.
	rotated := testkit.Decode[wcInstall](t, w.admin.Do(http.MethodPost, w.panel("/hmac-secret/rotate"), ""), http.StatusOK)
	require.NotEqual(t, w.install.HMACSecret, rotated.HMACSecret)
	require.NotNil(t, rotated.HMACPreviousUntil)
	require.Equal(t, w.install.Key, rotated.Key, "rotating the secret keeps the key")
	other := w.visitor()
	require.Equal(t, http.StatusOK, other.do(http.MethodPost, "/widget/v1/identify",
		`{"identifier":"user-7","identifier_hash":"`+sign(w.install.HMACSecret, "user-7")+`"}`).Code, "the previous secret still works")
	require.Equal(t, http.StatusOK, other.do(http.MethodPost, "/widget/v1/identify",
		`{"identifier":"user-7","identifier_hash":"`+sign(rotated.HMACSecret, "user-7")+`"}`).Code)

	// The visitor can end the conversation unless the admin turns that off.
	require.True(t, s.EndConv, "on by default, as in Chatwoot")
	w.save(func(s *wcSettings) { s.EndConv = false })
	require.Equal(t, "end_disabled", testkit.Code(t, v.do(http.MethodPost, "/widget/v1/conversation/resolve", ""), http.StatusForbidden))
	w.save(func(s *wcSettings) { s.EndConv = true })
	require.Equal(t, http.StatusOK, v.do(http.MethodPost, "/widget/v1/conversation/resolve", "").Code)
	require.True(t, v.thread().Conversation.Resolved)

	// Revoking the session ends the token.
	require.Equal(t, http.StatusNoContent, v.do(http.MethodPost, "/widget/v1/session/revoke", "").Code)
	require.Equal(t, "session_invalid", testkit.Code(t, v.do(http.MethodGet, "/widget/v1/conversation", ""), http.StatusUnauthorized))
	gone := testkit.Decode[wcDetail](t, w.admin.Do(http.MethodGet, "/api/v1/conversations/"+conv, ""), http.StatusOK)
	require.NotNil(t, gone.Visitor)
	require.False(t, gone.Visitor.Online, "a revoked visitor is not connected")

	// Neither the secret nor a token nor a message body went to the logs.
	logs := e.Logs.String()
	require.NotContains(t, logs, w.install.HMACSecret)
	require.NotContains(t, logs, rotated.HMACSecret)
	require.NotContains(t, logs, v.token)
	require.NotContains(t, logs, "tienen envío")
}

// wcDetail is what the web widget part of GET /conversations/{id} carries.
type wcDetail struct {
	Channel struct {
		Typing bool `json:"typing"`
	} `json:"channel"`
	Visitor *struct {
		Online  bool   `json:"online"`
		PageURL string `json:"page_url"`
		Browser string `json:"browser"`
	} `json:"visitor"`
}

// Spec 0028 §11: what a site, a token or a bot cannot do.
func TestWebchat_Refusals(t *testing.T) {
	e := testkit.New(t)
	a := newWebchat(t, e, "Acme", "admin@acme.example.com")
	b := newWebchat(t, e, "Globex", "admin@globex.example.com")
	a.save(func(s *wcSettings) { s.AllowedDomains = []string{"shop.example.com"} })
	h := e.Handler

	// A site that is not in the list cannot open a session, nor any site with a bad key.
	rec := wcCall(h, http.MethodPost, "/widget/v1/session", "https://evil.example.net", a.install.Key, "", `{}`)
	require.Equal(t, "origin_not_allowed", testkit.Code(t, rec, http.StatusForbidden))
	rec = wcCall(h, http.MethodPost, "/widget/v1/session", wcSite, "wc_not-a-real-key-000000", "", `{}`)
	require.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())

	// The preflight answers any site; the session itself decides.
	pre := wcCall(h, http.MethodOptions, "/widget/v1/session", "https://evil.example.net", "", "", "")
	require.Equal(t, http.StatusNoContent, pre.Code)
	require.Equal(t, "https://evil.example.net", pre.Header().Get("Access-Control-Allow-Origin"))
	require.Empty(t, pre.Header().Get("Access-Control-Allow-Credentials"))

	// A crawler gets nothing and leaves no visitor behind.
	visitors := e.Count(`SELECT count(*) FROM widget_visitors`)
	req := httptest.NewRequest(http.MethodPost, "/widget/v1/session", strings.NewReader(`{}`))
	req.Header.Set("Origin", wcSite)
	req.Header.Set("X-Omni-Widget", a.install.Key)
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)")
	bot := httptest.NewRecorder()
	h.ServeHTTP(bot, req)
	require.Equal(t, http.StatusNoContent, bot.Code)
	require.Equal(t, visitors, e.Count(`SELECT count(*) FROM widget_visitors`))

	v := a.visitor()
	v.send(uuid.New(), "hola")

	// Iframe calls only come from the widget's origin.
	rec = wcCall(h, http.MethodGet, "/widget/v1/conversation", wcSite, v.key, v.token, "")
	require.Equal(t, "origin_not_allowed", testkit.Code(t, rec, http.StatusForbidden))
	// No token, a made-up one, or company A's token with B's key: the same 401.
	for name, call := range map[string]*httptest.ResponseRecorder{
		"no token":      wcCall(h, http.MethodGet, "/widget/v1/conversation", testkit.WidgetOrigin, v.key, "", ""),
		"made-up token": wcCall(h, http.MethodGet, "/widget/v1/conversation", testkit.WidgetOrigin, v.key, "x"+v.token[1:], ""),
		"other company": wcCall(h, http.MethodGet, "/widget/v1/conversation", testkit.WidgetOrigin, b.install.Key, v.token, ""),
	} {
		require.Equal(t, "session_invalid", testkit.Code(t, call, http.StatusUnauthorized), name)
	}

	// A widget that requires identity refuses anonymous messages, and the admin's change of
	// the allowed sites applies to visitors already open on a site now out of the list.
	a.save(func(s *wcSettings) { s.HMACRequired = true })
	rec = v.do(http.MethodPost, "/widget/v1/messages", `{"client_message_id":"`+uuid.NewString()+`","body":"otra"}`)
	require.Equal(t, "identity_required", testkit.Code(t, rec, http.StatusUnauthorized))
	a.save(func(s *wcSettings) { s.HMACRequired = false; s.AllowedDomains = []string{"other.example.com"} })
	rec = v.do(http.MethodPost, "/widget/v1/messages", `{"client_message_id":"`+uuid.NewString()+`","body":"otra"}`)
	require.Equal(t, "origin_not_allowed", testkit.Code(t, rec, http.StatusForbidden))

	// Company B's admin cannot read nor change A's widget.
	require.Equal(t, http.StatusNotFound, b.admin.Do(http.MethodGet, a.panel(""), "").Code)
	require.Equal(t, http.StatusNotFound, b.admin.Do(http.MethodGet, a.panel("/install"), "").Code)
	require.Equal(t, http.StatusNotFound, b.admin.Do(http.MethodPost, a.panel("/hmac-secret/rotate"), "").Code)

	// An agent who is not an admin cannot see the identity secret.
	agent := e.Login(mustUser(e, "agent@acme.example.com", a.tenant, "agent"))
	agent.Activate(a.tenant)
	require.Equal(t, http.StatusForbidden, agent.Do(http.MethodGet, a.panel("/install"), "").Code)
}

// Spec 0028 §10: a visitor who sends its first messages from two tabs at once gets one
// conversation, and each message once.
func TestWebchat_FirstMessagesInParallel(t *testing.T) {
	e := testkit.New(t)
	w := newWebchat(t, e, "Acme", "admin@acme.example.com")
	v := w.visitor()

	const n = 8
	ids := make([]uuid.UUID, n)
	for i := range ids {
		ids[i] = uuid.New()
	}
	convs := make([]string, 2*n)
	var wg sync.WaitGroup
	for i := range 2 * n {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			b, _ := json.Marshal(map[string]string{"client_message_id": ids[i%n].String(), "body": "m" + itoa(i%n)})
			rec := v.do(http.MethodPost, "/widget/v1/messages", string(b))
			if rec.Code != http.StatusCreated {
				t.Errorf("message %d: %d %s", i, rec.Code, rec.Body.String())
				return
			}
			var s wcSent
			if err := json.Unmarshal(rec.Body.Bytes(), &s); err == nil && s.ConversationID != nil {
				convs[i] = *s.ConversationID
			}
		}(i)
	}
	wg.Wait()
	for _, c := range convs {
		require.Equal(t, convs[0], c, "one conversation")
	}
	require.Equal(t, 1, e.Count(`SELECT count(*) FROM conversations WHERE tenant_id = $1`, w.tenant))
	require.Equal(t, n, len(v.thread().Messages), "each message once")
}
