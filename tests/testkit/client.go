package testkit

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// Client is a browser with the cookies of one login.
type Client struct {
	Env     *Env
	Cookies []*http.Cookie
	CSRF    string
	UserID  uuid.UUID
	// Expect is the company the tab believes is active (X-Omni-Tenant), if set.
	Expect uuid.UUID
	// Language is the Accept-Language of the browser, if set.
	Language string
	// Extra are more request headers (for example If-Match), set on every request.
	Extra map[string]string
}

// Anon is a browser without session.
func (e *Env) Anon() *Client { return &Client{Env: e} }

// Login is a browser with the session of a user created by Env.User.
func (e *Env) Login(email string) *Client {
	e.T.Helper()
	c := e.Anon()
	rec := c.Do(http.MethodPost, "/api/v1/auth/login", `{"email":"`+email+`","password":"`+Password+`"}`)
	require.Equal(e.T, http.StatusOK, rec.Code, rec.Body.String())
	c.Cookies = rec.Result().Cookies()
	for _, k := range c.Cookies {
		if k.Name == "omni_csrf" {
			c.CSRF = k.Value
		}
	}
	var me struct {
		ID uuid.UUID `json:"id"`
	}
	require.NoError(e.T, json.Unmarshal(c.Do(http.MethodGet, "/api/v1/me", "").Body.Bytes(), &me))
	c.UserID = me.ID
	return c
}

// Do serves one request from the client's browser. An empty body means no body.
func (c *Client) Do(method, path, body string) *httptest.ResponseRecorder {
	c.Env.T.Helper()
	if body == "" {
		return c.DoRaw(method, path, nil, "")
	}
	return c.DoRaw(method, path, strings.NewReader(body), "application/json")
}

// Upload sends one file as multipart/form-data in the part named field.
func (c *Client) Upload(path, field, filename string, data []byte) *httptest.ResponseRecorder {
	c.Env.T.Helper()
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	fw, err := mw.CreateFormFile(field, filename)
	require.NoError(c.Env.T, err)
	_, err = fw.Write(data)
	require.NoError(c.Env.T, err)
	require.NoError(c.Env.T, mw.Close())
	return c.DoRaw(http.MethodPost, path, &b, mw.FormDataContentType())
}

// DoRaw serves one request with a body of any type; nil means no body.
func (c *Client) DoRaw(method, path string, r io.Reader, contentType string) *httptest.ResponseRecorder {
	c.Env.T.Helper()
	req := httptest.NewRequestWithContext(context.Background(), method, path, r)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Origin", Origin)
	if c.CSRF != "" {
		req.Header.Set("X-CSRF-Token", c.CSRF)
	}
	if c.Expect != uuid.Nil {
		req.Header.Set("X-Omni-Tenant", c.Expect.String())
	}
	if c.Language != "" {
		req.Header.Set("Accept-Language", c.Language)
	}
	for name, value := range c.Extra {
		req.Header.Set(name, value)
	}
	for _, k := range c.Cookies {
		req.AddCookie(k)
	}
	rec := httptest.NewRecorder()
	c.Env.Handler.ServeHTTP(rec, req)
	return rec
}

// Activate sets the active company of every session of the client's user, directly in the
// database.
func (c *Client) Activate(tenantID uuid.UUID) {
	c.Env.T.Helper()
	c.Env.Exec(`UPDATE sessions SET active_tenant_id = $1 WHERE user_id = $2`, tenantID, c.UserID)
}

// DialRealtime opens the WebSocket of the realtime gateway on srv (an httptest server over
// Env.Handler) with the cookies of the client and the application's Origin, unless
// origin is set. The response is returned also when the handshake is refused.
func (c *Client) DialRealtime(ctx context.Context, srv *httptest.Server, origin string) (*websocket.Conn, *http.Response, error) {
	c.Env.T.Helper()
	h := http.Header{}
	if origin == "" {
		origin = Origin
	}
	h.Set("Origin", origin)
	for _, k := range c.Cookies {
		h.Add("Cookie", k.Name+"="+k.Value)
	}
	if c.Expect != uuid.Nil {
		h.Set("X-Omni-Tenant", c.Expect.String())
	}
	return websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/api/v1/realtime", &websocket.DialOptions{HTTPHeader: h})
}
