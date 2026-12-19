package whatsapp

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// DefaultBaseURL is Meta's Graph API.
const DefaultBaseURL = "https://graph.facebook.com"

// DefaultVersion is used when no version is configured (WHATSAPP_GRAPH_API_VERSION).
const DefaultVersion = "v24.0"

// maxResponseBytes bounds what is read of a Graph answer.
const maxResponseBytes = 1 << 20

// Client calls the Graph API. It never logs: errors carry status and codes only, never the
// token, the body or Meta's message text (which can echo what was sent).
type Client struct {
	BaseURL string
	Version string
	HTTP    *http.Client
	// Files moves file bodies (downloads and uploads), with a longer timeout than HTTP.
	// Nil uses HTTP.
	Files *http.Client
}

// NewClient returns a client with a bounded timeout.
func NewClient(baseURL, version string) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	if version == "" {
		version = DefaultVersion
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, Proxy: http.ProxyFromEnvironment}
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Version: version,
		HTTP:    &http.Client{Timeout: 15 * time.Second, Transport: transport},
		Files:   &http.Client{Timeout: fileTimeout, Transport: transport},
	}
}

// Class says what to do with a failed call.
type Class string

// The classes of failure.
const (
	// ClassRetry: nothing was done at Meta (rate limit, server error, network before the
	// request was written). Trying again later is safe.
	ClassRetry Class = "retry"
	// ClassPermanent: Meta refused the request and will refuse it again.
	ClassPermanent Class = "permanent"
	// ClassToken: Meta does not accept the access token (expired, revoked).
	ClassToken Class = "token"
	// ClassUnknown: the request was written but no answer came; Meta may have acted on it.
	ClassUnknown Class = "unknown"
)

// Error is a failed Graph call. Code is Meta's error code (0 when there is none).
type Error struct {
	Class   Class
	Status  int
	Code    int
	Subcode int
}

func (e *Error) Error() string {
	return fmt.Sprintf("whatsapp: graph call failed: class=%s status=%d code=%d", e.Class, e.Status, e.Code)
}

// CodeString is the code to store on a failed message ("131047"), or the HTTP status when
// Meta gave no code ("http_503"), or the class.
func (e *Error) CodeString() string {
	switch {
	case e.Code != 0:
		return strconv.Itoa(e.Code)
	case e.Status != 0:
		return "http_" + strconv.Itoa(e.Status)
	}
	return string(e.Class)
}

// Meta error codes with a meaning of their own (Cloud API error codes).
const (
	CodeTokenInvalid  = 190
	CodeWindowClosed  = 131047
	codeRateLimit     = 130429
	codePairRateLimit = 131056
	codeSpamLimit     = 80007
	codeTemporary     = 2
)

// classify turns an HTTP status and Meta's code into a Class.
func classify(status, code int) Class {
	switch {
	case code == CodeTokenInvalid || status == http.StatusUnauthorized:
		return ClassToken
	case code == codeRateLimit || code == codePairRateLimit || code == codeSpamLimit || code == codeTemporary:
		return ClassRetry
	case status == http.StatusTooManyRequests || status >= 500:
		return ClassRetry
	}
	return ClassPermanent
}

type graphError struct {
	Error struct {
		Code    int `json:"code"`
		Subcode int `json:"error_subcode"`
	} `json:"error"`
}

// call makes one request. path is relative to the version ("123/messages"). A nil body
// sends no body. out, when not nil, receives the decoded answer.
func (c *Client) call(ctx context.Context, method, path, token string, query url.Values, body, out any) error {
	var reader io.Reader
	contentType := ""
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return &Error{Class: ClassPermanent}
		}
		reader, contentType = bytes.NewReader(b), "application/json"
	}
	return c.send(ctx, c.HTTP, method, path, token, query, contentType, reader, out)
}

// send makes one request with a body already encoded as contentType.
func (c *Client) send(ctx context.Context, hc *http.Client, method, path, token string, query url.Values, contentType string, body io.Reader, out any) error {
	u := c.BaseURL + "/" + c.Version + "/" + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var written atomic.Bool // set by the transport's goroutine
	trace := &httptrace.ClientTrace{WroteRequest: func(httptrace.WroteRequestInfo) { written.Store(true) }}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), method, u, body)
	if err != nil {
		return &Error{Class: ClassPermanent}
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := hc.Do(req)
	if err != nil {
		// A request that reached Meta and timed out may have been acted on; only a send
		// cares (the caller decides), so report it as unknown and let it choose.
		if written.Load() && method == http.MethodPost {
			return &Error{Class: ClassUnknown}
		}
		return &Error{Class: ClassRetry}
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		if method == http.MethodPost {
			return &Error{Class: ClassUnknown, Status: resp.StatusCode}
		}
		return &Error{Class: ClassRetry, Status: resp.StatusCode}
	}
	if resp.StatusCode >= 300 {
		var ge graphError
		_ = json.Unmarshal(raw, &ge)
		e := &Error{Class: classify(resp.StatusCode, ge.Error.Code), Status: resp.StatusCode, Code: ge.Error.Code, Subcode: ge.Error.Subcode}
		observeAPIError(ctx, e)
		return e
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			if method == http.MethodPost { // Meta took it; we cannot tell what came of it
				return &Error{Class: ClassUnknown, Status: resp.StatusCode}
			}
			return &Error{Class: ClassRetry, Status: resp.StatusCode}
		}
	}
	return nil
}

// AsError returns the *Error inside err, if any.
func AsError(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}

// files returns the client that moves file bodies.
func (c *Client) files() *http.Client {
	if c.Files != nil {
		return c.Files
	}
	return c.HTTP
}
